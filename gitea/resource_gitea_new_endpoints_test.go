package gitea

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sort"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

type recordedRequest struct {
	Method string
	Path   string
	Query  string
	Body   string
}

// fakeGitea records every request and answers with canned JSON per "METHOD path".
func fakeGitea(t *testing.T, responses map[string]string) (*GiteaClient, *[]recordedRequest) {
	t.Helper()
	var reqs []recordedRequest
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		reqs = append(reqs, recordedRequest{r.Method, r.URL.Path, r.URL.RawQuery, string(body)})
		resp, ok := responses[r.Method+" "+r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		if resp == "" {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(resp))
	}))
	t.Cleanup(server.Close)
	return newTestGiteaClient(t, server), &reqs
}

func findRequest(reqs []recordedRequest, method, path string) *recordedRequest {
	for i := range reqs {
		if reqs[i].Method == method && reqs[i].Path == path {
			return &reqs[i]
		}
	}
	return nil
}

func TestTagProtectionLifecycle(t *testing.T) {
	const tp = `{"id":3,"name_pattern":"v*","whitelist_usernames":["alice"],"whitelist_teams":["ops"]}`
	gc, reqs := fakeGitea(t, map[string]string{
		"POST /api/v1/repos/o/r/tag_protections":     tp,
		"GET /api/v1/repos/o/r/tag_protections/3":    tp,
		"DELETE /api/v1/repos/o/r/tag_protections/3": "",
	})
	r := resourceGiteaRepositoryTagProtection()
	d := schema.TestResourceDataRaw(t, r.Schema, map[string]interface{}{
		"repository_owner":    "o",
		"repository":          "r",
		"name_pattern":        "v*",
		"whitelist_usernames": []interface{}{"alice"},
		"whitelist_teams":     []interface{}{"ops"},
	})

	if diags := r.CreateContext(context.Background(), d, gc); diags.HasError() {
		t.Fatalf("create: %v", diags)
	}
	if d.Id() != "o:r:3" {
		t.Fatalf("unexpected id %q", d.Id())
	}
	var sent tagProtectionOption
	if err := json.Unmarshal([]byte(findRequest(*reqs, "POST", "/api/v1/repos/o/r/tag_protections").Body), &sent); err != nil {
		t.Fatal(err)
	}
	if sent.NamePattern != "v*" || len(sent.WhitelistUsernames) != 1 || sent.WhitelistTeams[0] != "ops" {
		t.Fatalf("unexpected create body %+v", sent)
	}
	if diags := r.ReadContext(context.Background(), d, gc); diags.HasError() {
		t.Fatalf("read: %v", diags)
	}
	if diags := r.DeleteContext(context.Background(), d, gc); diags.HasError() {
		t.Fatalf("delete: %v", diags)
	}
}

func TestTagProtectionReadGone(t *testing.T) {
	gc, _ := fakeGitea(t, nil)
	r := resourceGiteaRepositoryTagProtection()
	d := schema.TestResourceDataRaw(t, r.Schema, map[string]interface{}{})
	d.SetId("o:r:9")
	if diags := r.ReadContext(context.Background(), d, gc); diags.HasError() {
		t.Fatalf("read: %v", diags)
	}
	if d.Id() != "" {
		t.Fatal("expected a 404 to clear the resource from state")
	}
}

func TestWikiPageEncodesContent(t *testing.T) {
	content := "# Hello"
	enc := base64.StdEncoding.EncodeToString([]byte(content))
	gc, reqs := fakeGitea(t, map[string]string{
		"POST /api/v1/repos/o/r/wiki/new": `{"title":"Home page","sub_url":"Home-page","html_url":"http://x/wiki/Home-page","content_base64":"` + enc + `"}`,
	})
	r := resourceGiteaRepositoryWikiPage()
	d := schema.TestResourceDataRaw(t, r.Schema, map[string]interface{}{
		"repository_owner": "o", "repository": "r", "title": "Home page", "content": content,
	})
	if diags := r.CreateContext(context.Background(), d, gc); diags.HasError() {
		t.Fatalf("create: %v", diags)
	}
	if d.Id() != "o:r:Home-page" || d.Get("content").(string) != content {
		t.Fatalf("unexpected state id=%q content=%q", d.Id(), d.Get("content"))
	}
	var sent wikiPageOption
	_ = json.Unmarshal([]byte(findRequest(*reqs, "POST", "/api/v1/repos/o/r/wiki/new").Body), &sent)
	if sent.ContentBase64 != enc || sent.Title != "Home page" {
		t.Fatalf("unexpected body %+v", sent)
	}
}

func TestProjectScopes(t *testing.T) {
	cases := map[string]struct {
		raw  map[string]interface{}
		want string
	}{
		"user": {map[string]interface{}{"scope": "user"}, "/api/v1/user/projects"},
		"org":  {map[string]interface{}{"scope": "org", "org": "acme"}, "/api/v1/orgs/acme/projects"},
		"repo": {map[string]interface{}{"scope": "repo", "repository_owner": "o", "repository": "r"}, "/api/v1/repos/o/r/projects"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			gc, reqs := fakeGitea(t, map[string]string{
				"POST " + tc.want: `{"id":5,"title":"Board","state":"open"}`,
			})
			r := resourceGiteaProject()
			tc.raw["title"] = "Board"
			d := schema.TestResourceDataRaw(t, r.Schema, tc.raw)
			if diags := r.CreateContext(context.Background(), d, gc); diags.HasError() {
				t.Fatalf("create: %v", diags)
			}
			if d.Id() != "5" || findRequest(*reqs, "POST", tc.want) == nil {
				t.Fatalf("id=%q requests=%v", d.Id(), *reqs)
			}
		})
	}

	r := resourceGiteaProject()
	d := schema.TestResourceDataRaw(t, r.Schema, map[string]interface{}{"scope": "admin", "title": "x"})
	gc, _ := fakeGitea(t, nil)
	if diags := r.CreateContext(context.Background(), d, gc); !diags.HasError() {
		t.Fatal("expected admin scope to be rejected for projects")
	}
}

func TestProjectColumnSetsDefault(t *testing.T) {
	base := "/api/v1/repos/o/r/projects/5/columns"
	gc, reqs := fakeGitea(t, map[string]string{
		"POST " + base:                `{"id":8,"title":"Todo"}`,
		"PATCH " + base + "/8":        `{"id":8}`,
		"POST " + base + "/8/default": "",
		"GET " + base + "/8":          `{"id":8,"title":"Todo","color":"#fff","default":true,"sorting":0}`,
	})
	r := resourceGiteaProjectColumn()
	d := schema.TestResourceDataRaw(t, r.Schema, map[string]interface{}{
		"scope": "repo", "repository_owner": "o", "repository": "r", "project_id": 5, "title": "Todo", "is_default": true,
	})
	if diags := r.CreateContext(context.Background(), d, gc); diags.HasError() {
		t.Fatalf("create: %v", diags)
	}
	if findRequest(*reqs, "POST", base+"/8/default") == nil {
		t.Fatal("expected the column to be promoted to default")
	}
	if !d.Get("is_default").(bool) || d.Id() != "8" {
		t.Fatalf("unexpected state id=%q default=%v", d.Id(), d.Get("is_default"))
	}
}

func TestProjectIssueFindsColumn(t *testing.T) {
	base := "/api/v1/user/projects/5"
	gc, _ := fakeGitea(t, map[string]string{
		"POST " + base + "/columns/1/issues/77": `{}`,
		"GET " + base + "/columns":              `[{"id":1},{"id":2}]`,
		"GET " + base + "/columns/1/issues":     `[]`,
		"GET " + base + "/columns/2/issues":     `[{"id":77}]`,
	})
	r := resourceGiteaProjectIssue()
	d := schema.TestResourceDataRaw(t, r.Schema, map[string]interface{}{
		"scope": "user", "project_id": 5, "issue_id": 77, "column_id": 1,
	})
	if diags := r.CreateContext(context.Background(), d, gc); diags.HasError() {
		t.Fatalf("create: %v", diags)
	}
	if got := d.Get("column_id").(int); got != 2 {
		t.Fatalf("expected drift to column 2 to be detected, got %d", got)
	}
}

func TestOrgBlockQueryNote(t *testing.T) {
	gc, reqs := fakeGitea(t, map[string]string{"PUT /api/v1/orgs/acme/blocks/troll": ""})
	r := resourceGiteaOrgBlock()
	d := schema.TestResourceDataRaw(t, r.Schema, map[string]interface{}{"org": "acme", "username": "troll", "note": "spam & abuse"})
	if diags := r.CreateContext(context.Background(), d, gc); diags.HasError() {
		t.Fatalf("create: %v", diags)
	}
	req := findRequest(*reqs, "PUT", "/api/v1/orgs/acme/blocks/troll")
	if req == nil || req.Query != "note=spam+%26+abuse" || d.Id() != "acme:troll" {
		t.Fatalf("unexpected request %+v id=%q", req, d.Id())
	}
}

func TestUserBadgeTracksOnlyManaged(t *testing.T) {
	path := "/api/v1/admin/users/bob/badges"
	gc, reqs := fakeGitea(t, map[string]string{
		"POST " + path:   "",
		"DELETE " + path: "",
		"GET " + path:    `[{"slug":"b"},{"slug":"c"},{"slug":"other"}]`,
	})
	r := resourceGiteaUserBadge()
	d := schema.TestResourceDataRaw(t, r.Schema, map[string]interface{}{"username": "bob", "badge_slugs": []interface{}{"b", "c"}})
	if diags := r.CreateContext(context.Background(), d, gc); diags.HasError() {
		t.Fatalf("create: %v", diags)
	}
	got := stringSetToSlice(d, "badge_slugs")
	sort.Strings(got)
	if len(got) != 2 || got[0] != "b" || got[1] != "c" {
		t.Fatalf("badges awarded elsewhere must not show up as drift, got %v", got)
	}
	if diags := r.DeleteContext(context.Background(), d, gc); diags.HasError() {
		t.Fatalf("delete: %v", diags)
	}
	if req := findRequest(*reqs, "DELETE", path); req == nil || req.Body != `{"badge_slugs":["b","c"]}` && req.Body != `{"badge_slugs":["c","b"]}` {
		t.Fatalf("unexpected delete request %+v", req)
	}
}

func TestAdminWebhookCreate(t *testing.T) {
	gc, reqs := fakeGitea(t, map[string]string{
		"POST /api/v1/admin/hooks": `{"id":4,"type":"gitea","active":true,"events":["push"],"config":{"url":"http://hook","content_type":"json"},"created_at":"2026-01-01T00:00:00Z"}`,
	})
	r := resourceGiteaAdminWebhook()
	if _, ok := r.Schema["org"]; ok {
		t.Fatal("admin webhook must not expose the org field")
	}
	d := schema.TestResourceDataRaw(t, r.Schema, map[string]interface{}{
		"type": "gitea", "url": "http://hook", "events": []interface{}{"push"},
	})
	if diags := r.CreateContext(context.Background(), d, gc); diags.HasError() {
		t.Fatalf("create: %v", diags)
	}
	if d.Id() != "4" || d.Get("url").(string) != "http://hook" || findRequest(*reqs, "POST", "/api/v1/admin/hooks") == nil {
		t.Fatalf("unexpected state id=%q url=%q", d.Id(), d.Get("url"))
	}
}

func TestAvatarAndEmailAndSubscription(t *testing.T) {
	gc, reqs := fakeGitea(t, map[string]string{
		"POST /api/v1/orgs/acme/avatar":      "",
		"DELETE /api/v1/orgs/acme/avatar":    "",
		"POST /api/v1/user/emails":           `[{"email":"a@b.c"}]`,
		"GET /api/v1/user/emails":            `[{"email":"A@b.c","primary":false,"verified":true}]`,
		"PUT /api/v1/repos/o/r/subscription": `{"subscribed":true}`,
		"GET /api/v1/repos/o/r/subscription": `{"subscribed":false}`,
	})
	ctx := context.Background()

	ar := resourceGiteaOrgAvatar()
	ad := schema.TestResourceDataRaw(t, ar.Schema, map[string]interface{}{"org": "acme", "image_base64": "aGk="})
	if diags := ar.CreateContext(ctx, ad, gc); diags.HasError() {
		t.Fatalf("avatar create: %v", diags)
	}
	if req := findRequest(*reqs, "POST", "/api/v1/orgs/acme/avatar"); req == nil || req.Body != `{"image":"aGk="}` {
		t.Fatalf("unexpected avatar request %+v", req)
	}
	if diags := ar.DeleteContext(ctx, ad, gc); diags.HasError() {
		t.Fatalf("avatar delete: %v", diags)
	}

	er := resourceGiteaUserEmail()
	ed := schema.TestResourceDataRaw(t, er.Schema, map[string]interface{}{"email": "a@b.c"})
	if diags := er.CreateContext(ctx, ed, gc); diags.HasError() {
		t.Fatalf("email create: %v", diags)
	}
	if !ed.Get("verified").(bool) {
		t.Fatal("expected email lookup to be case-insensitive")
	}

	sr := resourceGiteaRepositorySubscription()
	sd := schema.TestResourceDataRaw(t, sr.Schema, map[string]interface{}{"repository_owner": "o", "repository": "r"})
	if diags := sr.CreateContext(ctx, sd, gc); diags.HasError() {
		t.Fatalf("subscription create: %v", diags)
	}
	if diags := sr.ReadContext(ctx, sd, gc); diags.HasError() {
		t.Fatalf("subscription read: %v", diags)
	}
	if sd.Id() != "" {
		t.Fatal("an unsubscribed repository must be removed from state")
	}
}
