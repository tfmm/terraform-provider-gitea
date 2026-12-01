package gitea

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

// Project boards (Gitea 28): a project belongs to the authenticated user, an
// organisation, or a repository, and holds columns that issues are placed in.
// The SDK has no bindings for any of it.

const (
	projectIDField          = "project_id"
	projectTitleField       = "title"
	projectCardTypeField    = "card_type"
	projectTemplateField    = "template_type"
	projectStateField       = "state"
	projectColumnColorField = "color"
	projectSortingField     = "sorting"
	projectDefaultField     = "is_default"
	projectColumnIDField    = "column_id"
	projectIssueIDField     = "issue_id"
	projectHTMLURLField     = "html_url"
)

type projectCreateOption struct {
	Title        string `json:"title"`
	Description  string `json:"description,omitempty"`
	CardType     string `json:"card_type,omitempty"`
	TemplateType string `json:"template_type,omitempty"`
}

type projectEditOption struct {
	Title       string `json:"title"`
	Description string `json:"description"`
	CardType    string `json:"card_type,omitempty"`
	State       string `json:"state,omitempty"`
}

type projectResponse struct {
	ID           int64  `json:"id"`
	Title        string `json:"title"`
	Description  string `json:"description"`
	CardType     string `json:"card_type"`
	TemplateType string `json:"template_type"`
	State        string `json:"state"`
	HTMLURL      string `json:"html_url"`
}

// projectScopeSchema is the identity of the account a project lives under.
func projectScopeSchema() map[string]*schema.Schema {
	s := actionScopeSchema()
	s[actionScopeField].Description = "Where the project lives: `user` (the authenticated user), `org`, or `repo`."
	return s
}

func projectScope(d *schema.ResourceData) (string, error) {
	cfg, err := resolveActionScope(d)
	if err != nil {
		return "", err
	}
	return projectBasePath(cfg)
}

// parseProjectImportScope turns the leading import ID segments into scope
// fields and returns the remaining segments: `user/<rest>`, `org/<org>/<rest>`
// or `repo/<owner>/<repo>/<rest>`, where rest holds the numeric IDs.
func parseProjectImportScope(d *schema.ResourceData, ids int) ([]string, error) {
	parts := strings.Split(d.Id(), "/")
	need := map[string]int{actionScopeUser: 1, actionScopeOrg: 2, actionScopeRepo: 3}
	n, ok := need[parts[0]]
	if !ok || len(parts) != n+ids {
		return nil, fmt.Errorf("unexpected ID format (%q), expected user/<ids>, org/<org>/<ids> or repo/<owner>/<repo>/<ids>", d.Id())
	}
	if err := d.Set(actionScopeField, parts[0]); err != nil {
		return nil, err
	}
	switch parts[0] {
	case actionScopeOrg:
		if err := d.Set(actionOrgField, parts[1]); err != nil {
			return nil, err
		}
	case actionScopeRepo:
		if err := d.Set(repositoryOwnerField, parts[1]); err != nil {
			return nil, err
		}
		if err := d.Set(repositoryNameField, parts[2]); err != nil {
			return nil, err
		}
	}
	return parts[n:], nil
}

func setProjectData(d *schema.ResourceData, p *projectResponse) error {
	d.SetId(strconv.FormatInt(p.ID, 10))
	for k, v := range map[string]interface{}{
		projectTitleField:    p.Title,
		descriptionField:     p.Description,
		projectCardTypeField: p.CardType,
		projectStateField:    p.State,
		projectHTMLURLField:  p.HTMLURL,
	} {
		if err := d.Set(k, v); err != nil {
			return err
		}
	}
	return nil
}

func resourceProjectCreate(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	client := meta.(*GiteaClient)
	base, err := projectScope(d)
	if err != nil {
		return diag.FromErr(err)
	}

	opt := projectCreateOption{
		Title:        d.Get(projectTitleField).(string),
		Description:  d.Get(descriptionField).(string),
		CardType:     d.Get(projectCardTypeField).(string),
		TemplateType: d.Get(projectTemplateField).(string),
	}
	var p projectResponse
	if err := client.rawJSON("POST", base, opt, &p); err != nil {
		return diag.FromErr(err)
	}
	d.SetId(strconv.FormatInt(p.ID, 10))

	// The create option has no state, so a project meant to be closed needs a follow-up edit.
	if d.Get(projectStateField).(string) == "closed" {
		return resourceProjectUpdate(ctx, d, meta)
	}
	return diag.FromErr(setProjectData(d, &p))
}

func resourceProjectRead(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	client := meta.(*GiteaClient)
	base, err := projectScope(d)
	if err != nil {
		return diag.FromErr(err)
	}

	var p projectResponse
	if err := client.rawJSON("GET", base+"/"+d.Id(), nil, &p); err != nil {
		if isRawNotFound(err) {
			d.SetId("")
			return nil
		}
		return diag.FromErr(err)
	}
	return diag.FromErr(setProjectData(d, &p))
}

func resourceProjectUpdate(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	client := meta.(*GiteaClient)
	base, err := projectScope(d)
	if err != nil {
		return diag.FromErr(err)
	}

	opt := projectEditOption{
		Title:       d.Get(projectTitleField).(string),
		Description: d.Get(descriptionField).(string),
		CardType:    d.Get(projectCardTypeField).(string),
		State:       d.Get(projectStateField).(string),
	}
	var p projectResponse
	if err := client.rawJSON("PATCH", base+"/"+d.Id(), opt, &p); err != nil {
		return diag.FromErr(err)
	}
	return diag.FromErr(setProjectData(d, &p))
}

func resourceProjectDelete(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	client := meta.(*GiteaClient)
	base, err := projectScope(d)
	if err != nil {
		return diag.FromErr(err)
	}
	if err := client.rawJSON("DELETE", base+"/"+d.Id(), nil, nil); err != nil && !isRawNotFound(err) {
		return diag.FromErr(err)
	}
	return nil
}

func resourceGiteaProject() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceProjectCreate,
		ReadContext:   resourceProjectRead,
		UpdateContext: resourceProjectUpdate,
		DeleteContext: resourceProjectDelete,
		Importer: &schema.ResourceImporter{
			StateContext: func(ctx context.Context, d *schema.ResourceData, meta interface{}) ([]*schema.ResourceData, error) {
				rest, err := parseProjectImportScope(d, 1)
				if err != nil {
					return nil, err
				}
				d.SetId(rest[0])
				return []*schema.ResourceData{d}, nil
			},
		},
		Schema: mergeSchemaMaps(projectScopeSchema(), map[string]*schema.Schema{
			projectTitleField: {Type: schema.TypeString, Required: true, Description: "The project title."},
			descriptionField:  {Type: schema.TypeString, Optional: true, Description: "The project description."},
			projectCardTypeField: {
				Type:        schema.TypeString,
				Optional:    true,
				Computed:    true,
				Description: "Card type: `text_only` or `images_and_text`.",
			},
			projectTemplateField: {
				Type:        schema.TypeString,
				Optional:    true,
				ForceNew:    true,
				Description: "Column template applied at creation: `none`, `basic_kanban` or `bug_triage`. Not returned by Gitea, so not refreshed.",
			},
			projectStateField: {
				Type:        schema.TypeString,
				Optional:    true,
				Computed:    true,
				Description: "`open` or `closed`.",
			},
			projectHTMLURLField: {Type: schema.TypeString, Computed: true, Description: "Web URL of the project."},
		}),
		Description: "`gitea_project` manages a project board of the authenticated user, an organisation or a repository (Gitea >= 28.0.0). " +
			"Import with `user/<id>`, `org/<org>/<id>` or `repo/<owner>/<repo>/<id>`.",
	}
}
