package gitea

import (
	"context"
	"encoding/base64"
	"fmt"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

const (
	wikiTitleField   = "title"
	wikiContentField = "content"
	wikiMessageField = "message"
	wikiSubURLField  = "sub_url"
	wikiHTMLURLField = "html_url"
)

type wikiPageOption struct {
	Title         string `json:"title"`
	ContentBase64 string `json:"content_base64"`
	Message       string `json:"message,omitempty"`
}

type wikiPageResponse struct {
	Title         string `json:"title"`
	ContentBase64 string `json:"content_base64"`
	SubURL        string `json:"sub_url"`
	HTMLURL       string `json:"html_url"`
}

func buildWikiPageOption(d *schema.ResourceData) wikiPageOption {
	return wikiPageOption{
		Title:         d.Get(wikiTitleField).(string),
		ContentBase64: base64.StdEncoding.EncodeToString([]byte(d.Get(wikiContentField).(string))),
		Message:       d.Get(wikiMessageField).(string),
	}
}

func setWikiPageData(d *schema.ResourceData, owner, repo string, page *wikiPageResponse) error {
	content, err := base64.StdEncoding.DecodeString(page.ContentBase64)
	if err != nil {
		return fmt.Errorf("decoding wiki page content: %w", err)
	}
	d.SetId(buildThreePartID(owner, repo, page.SubURL))
	for k, v := range map[string]interface{}{
		repositoryOwnerField: owner,
		repositoryNameField:  repo,
		wikiTitleField:       page.Title,
		wikiContentField:     string(content),
		wikiSubURLField:      page.SubURL,
		wikiHTMLURLField:     page.HTMLURL,
	} {
		if err := d.Set(k, v); err != nil {
			return err
		}
	}
	return nil
}

func resourceWikiPageCreate(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	client := meta.(*GiteaClient)
	owner := d.Get(repositoryOwnerField).(string)
	repo := d.Get(repositoryNameField).(string)

	var page wikiPageResponse
	if err := client.rawJSON("POST", repoPath(owner, repo)+"/wiki/new", buildWikiPageOption(d), &page); err != nil {
		return diag.FromErr(err)
	}
	return diag.FromErr(setWikiPageData(d, owner, repo, &page))
}

func resourceWikiPageRead(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	client := meta.(*GiteaClient)
	owner, repo, subURL, err := parseThreePartID(d.Id(), "owner", "repository", "page")
	if err != nil {
		return diag.FromErr(err)
	}

	var page wikiPageResponse
	if err := client.rawJSON("GET", fmt.Sprintf("%s/wiki/page/%s", repoPath(owner, repo), esc(subURL)), nil, &page); err != nil {
		if isRawNotFound(err) {
			d.SetId("")
			return nil
		}
		return diag.FromErr(err)
	}
	return diag.FromErr(setWikiPageData(d, owner, repo, &page))
}

func resourceWikiPageUpdate(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	client := meta.(*GiteaClient)
	owner, repo, subURL, err := parseThreePartID(d.Id(), "owner", "repository", "page")
	if err != nil {
		return diag.FromErr(err)
	}

	var page wikiPageResponse
	if err := client.rawJSON("PATCH", fmt.Sprintf("%s/wiki/page/%s", repoPath(owner, repo), esc(subURL)), buildWikiPageOption(d), &page); err != nil {
		return diag.FromErr(err)
	}
	return diag.FromErr(setWikiPageData(d, owner, repo, &page))
}

func resourceWikiPageDelete(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	client := meta.(*GiteaClient)
	owner, repo, subURL, err := parseThreePartID(d.Id(), "owner", "repository", "page")
	if err != nil {
		return diag.FromErr(err)
	}
	if err := client.rawJSON("DELETE", fmt.Sprintf("%s/wiki/page/%s", repoPath(owner, repo), esc(subURL)), nil, nil); err != nil && !isRawNotFound(err) {
		return diag.FromErr(err)
	}
	return nil
}

func resourceGiteaRepositoryWikiPage() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceWikiPageCreate,
		ReadContext:   resourceWikiPageRead,
		UpdateContext: resourceWikiPageUpdate,
		DeleteContext: resourceWikiPageDelete,
		Importer: &schema.ResourceImporter{
			StateContext: schema.ImportStatePassthroughContext,
		},
		Schema: mergeSchemaMaps(repositoryIdentitySchema(), map[string]*schema.Schema{
			wikiTitleField: {
				Type:        schema.TypeString,
				Required:    true,
				Description: "The page title. Changing it renames the page.",
			},
			wikiContentField: {
				Type:        schema.TypeString,
				Required:    true,
				Description: "The page content (markdown). Sent base64 encoded to the API.",
			},
			wikiMessageField: {
				Type:        schema.TypeString,
				Optional:    true,
				Description: "Optional commit message for the wiki change.",
			},
			wikiSubURLField: {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "The URL-safe page name Gitea assigned (used in the resource ID).",
			},
			wikiHTMLURLField: {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "Web URL of the page.",
			},
		}),
		Description: "`gitea_repository_wiki_page` manages a page of a repository wiki. The repository's wiki must be enabled. " +
			"Import with `<owner>:<repository>:<sub_url>`.",
	}
}
