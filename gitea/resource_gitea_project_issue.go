package gitea

import (
	"context"
	"fmt"
	"strconv"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

type projectIssueMoveOption struct {
	ColumnID int64  `json:"column_id"`
	Sorting  *int64 `json:"sorting,omitempty"`
}

type projectIssueResponse struct {
	ID int64 `json:"id"`
}

func projectIssueBase(d *schema.ResourceData) (string, error) {
	base, err := projectScope(d)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s/%d", base, d.Get(projectIDField).(int)), nil
}

func resourceProjectIssueCreate(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	client := meta.(*GiteaClient)
	base, err := projectIssueBase(d)
	if err != nil {
		return diag.FromErr(err)
	}
	issueID := d.Get(projectIssueIDField).(int)
	path := fmt.Sprintf("%s/columns/%d/issues/%d", base, d.Get(projectColumnIDField).(int), issueID)
	if err := client.rawJSON("POST", path, nil, nil); err != nil {
		return diag.FromErr(err)
	}
	d.SetId(strconv.Itoa(issueID))
	return resourceProjectIssueRead(ctx, d, meta)
}

// resourceProjectIssueRead looks for the issue in the configured column and, if
// it was moved elsewhere, in the project's other columns.
func resourceProjectIssueRead(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	client := meta.(*GiteaClient)
	base, err := projectIssueBase(d)
	if err != nil {
		return diag.FromErr(err)
	}
	issueID := int64(d.Get(projectIssueIDField).(int))

	var columns []projectColumnResponse
	if err := client.rawJSON("GET", base+"/columns", nil, &columns); err != nil {
		if isRawNotFound(err) {
			d.SetId("")
			return nil
		}
		return diag.FromErr(err)
	}

	for _, col := range columns {
		for page := 1; ; page++ {
			var issues []projectIssueResponse
			path := fmt.Sprintf("%s/columns/%d/issues?page=%d&limit=50", base, col.ID, page)
			if err := client.rawJSON("GET", path, nil, &issues); err != nil {
				return diag.FromErr(err)
			}
			for _, issue := range issues {
				if issue.ID == issueID {
					return diag.FromErr(d.Set(projectColumnIDField, int(col.ID)))
				}
			}
			if len(issues) < 50 {
				break
			}
		}
	}
	d.SetId("")
	return nil
}

func resourceProjectIssueUpdate(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	client := meta.(*GiteaClient)
	base, err := projectIssueBase(d)
	if err != nil {
		return diag.FromErr(err)
	}
	opt := projectIssueMoveOption{ColumnID: int64(d.Get(projectColumnIDField).(int))}
	if v, ok := d.GetOk(projectSortingField); ok {
		sorting := int64(v.(int))
		opt.Sorting = &sorting
	}
	path := fmt.Sprintf("%s/issues/%d/move", base, d.Get(projectIssueIDField).(int))
	if err := client.rawJSON("POST", path, opt, nil); err != nil {
		return diag.FromErr(err)
	}
	return resourceProjectIssueRead(ctx, d, meta)
}

func resourceProjectIssueDelete(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	client := meta.(*GiteaClient)
	base, err := projectIssueBase(d)
	if err != nil {
		return diag.FromErr(err)
	}
	path := fmt.Sprintf("%s/columns/%d/issues/%d", base, d.Get(projectColumnIDField).(int), d.Get(projectIssueIDField).(int))
	if err := client.rawJSON("DELETE", path, nil, nil); err != nil && !isRawNotFound(err) {
		return diag.FromErr(err)
	}
	return nil
}

func resourceGiteaProjectIssue() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceProjectIssueCreate,
		ReadContext:   resourceProjectIssueRead,
		UpdateContext: resourceProjectIssueUpdate,
		DeleteContext: resourceProjectIssueDelete,
		Importer: &schema.ResourceImporter{
			StateContext: func(ctx context.Context, d *schema.ResourceData, meta interface{}) ([]*schema.ResourceData, error) {
				rest, err := parseProjectImportScope(d, 2)
				if err != nil {
					return nil, err
				}
				projectID, err := strconv.Atoi(rest[0])
				if err != nil {
					return nil, fmt.Errorf("invalid project id %q: %w", rest[0], err)
				}
				issueID, err := strconv.Atoi(rest[1])
				if err != nil {
					return nil, fmt.Errorf("invalid issue id %q: %w", rest[1], err)
				}
				if err := d.Set(projectIDField, projectID); err != nil {
					return nil, err
				}
				if err := d.Set(projectIssueIDField, issueID); err != nil {
					return nil, err
				}
				d.SetId(rest[1])
				return []*schema.ResourceData{d}, nil
			},
		},
		Schema: mergeSchemaMaps(projectScopeSchema(), map[string]*schema.Schema{
			projectIDField: {Type: schema.TypeInt, Required: true, ForceNew: true, Description: "The ID of the project."},
			projectIssueIDField: {
				Type:        schema.TypeInt,
				Required:    true,
				ForceNew:    true,
				Description: "The global ID of the issue (not its repository-local index).",
			},
			projectColumnIDField: {
				Type:        schema.TypeInt,
				Required:    true,
				Description: "The column the issue sits in. Changing it moves the issue.",
			},
			projectSortingField: {
				Type:        schema.TypeInt,
				Optional:    true,
				Description: "Position within the column, ascending. Omit to append. Only applied when moving the issue.",
			},
		}),
		Description: "`gitea_project_issue` places an issue in a column of a project board (Gitea >= 28.0.0). " +
			"Import with `user/<project_id>/<issue_id>`, `org/<org>/<project_id>/<issue_id>` or `repo/<owner>/<repo>/<project_id>/<issue_id>`.",
	}
}
