package gitea

import (
	"context"
	"fmt"
	"strconv"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

type projectColumnCreateOption struct {
	Title string `json:"title"`
	Color string `json:"color,omitempty"`
}

type projectColumnEditOption struct {
	Title   string `json:"title"`
	Color   string `json:"color"`
	Sorting *int64 `json:"sorting,omitempty"`
}

type projectColumnResponse struct {
	ID      int64  `json:"id"`
	Title   string `json:"title"`
	Color   string `json:"color"`
	Default bool   `json:"default"`
	Sorting int64  `json:"sorting"`
}

func projectColumnBase(d *schema.ResourceData) (string, error) {
	base, err := projectScope(d)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s/%d/columns", base, d.Get(projectIDField).(int)), nil
}

func setProjectColumnData(d *schema.ResourceData, c *projectColumnResponse) error {
	d.SetId(strconv.FormatInt(c.ID, 10))
	for k, v := range map[string]interface{}{
		projectTitleField:       c.Title,
		projectColumnColorField: c.Color,
		projectDefaultField:     c.Default,
		projectSortingField:     int(c.Sorting),
	} {
		if err := d.Set(k, v); err != nil {
			return err
		}
	}
	return nil
}

func resourceProjectColumnCreate(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	client := meta.(*GiteaClient)
	base, err := projectColumnBase(d)
	if err != nil {
		return diag.FromErr(err)
	}

	var c projectColumnResponse
	opt := projectColumnCreateOption{Title: d.Get(projectTitleField).(string), Color: d.Get(projectColumnColorField).(string)}
	if err := client.rawJSON("POST", base, opt, &c); err != nil {
		return diag.FromErr(err)
	}
	d.SetId(strconv.FormatInt(c.ID, 10))
	return resourceProjectColumnUpdate(ctx, d, meta)
}

func resourceProjectColumnRead(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	client := meta.(*GiteaClient)
	base, err := projectColumnBase(d)
	if err != nil {
		return diag.FromErr(err)
	}

	var c projectColumnResponse
	if err := client.rawJSON("GET", base+"/"+d.Id(), nil, &c); err != nil {
		if isRawNotFound(err) {
			d.SetId("")
			return nil
		}
		return diag.FromErr(err)
	}
	return diag.FromErr(setProjectColumnData(d, &c))
}

// resourceProjectColumnUpdate also runs right after create: the create option
// only carries title and colour, so sorting and default are applied here.
func resourceProjectColumnUpdate(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	client := meta.(*GiteaClient)
	base, err := projectColumnBase(d)
	if err != nil {
		return diag.FromErr(err)
	}

	opt := projectColumnEditOption{
		Title: d.Get(projectTitleField).(string),
		Color: d.Get(projectColumnColorField).(string),
	}
	if v, ok := d.GetOk(projectSortingField); ok {
		sorting := int64(v.(int))
		opt.Sorting = &sorting
	}
	if err := client.rawJSON("PATCH", base+"/"+d.Id(), opt, nil); err != nil {
		return diag.FromErr(err)
	}

	// Gitea can only promote a column to default; another column taking over demotes this one.
	if d.Get(projectDefaultField).(bool) {
		if err := client.rawJSON("POST", base+"/"+d.Id()+"/default", nil, nil); err != nil {
			return diag.FromErr(err)
		}
	}
	return resourceProjectColumnRead(ctx, d, meta)
}

func resourceProjectColumnDelete(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	client := meta.(*GiteaClient)
	base, err := projectColumnBase(d)
	if err != nil {
		return diag.FromErr(err)
	}
	if err := client.rawJSON("DELETE", base+"/"+d.Id(), nil, nil); err != nil && !isRawNotFound(err) {
		return diag.FromErr(err)
	}
	return nil
}

func resourceGiteaProjectColumn() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceProjectColumnCreate,
		ReadContext:   resourceProjectColumnRead,
		UpdateContext: resourceProjectColumnUpdate,
		DeleteContext: resourceProjectColumnDelete,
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
				if err := d.Set(projectIDField, projectID); err != nil {
					return nil, err
				}
				d.SetId(rest[1])
				return []*schema.ResourceData{d}, nil
			},
		},
		Schema: mergeSchemaMaps(projectScopeSchema(), map[string]*schema.Schema{
			projectIDField: {
				Type:        schema.TypeInt,
				Required:    true,
				ForceNew:    true,
				Description: "The ID of the project (`gitea_project.id`).",
			},
			projectTitleField:       {Type: schema.TypeString, Required: true, Description: "The column title."},
			projectColumnColorField: {Type: schema.TypeString, Optional: true, Computed: true, Description: "The column colour, e.g. `#ff0000`."},
			projectSortingField:     {Type: schema.TypeInt, Optional: true, Computed: true, Description: "Position of the column; lower sorts first."},
			projectDefaultField: {
				Type:        schema.TypeBool,
				Optional:    true,
				Computed:    true,
				Description: "Make this the project's default column, where newly assigned issues land. Setting it to false does nothing: promote another column instead.",
			},
		}),
		Description: "`gitea_project_column` manages a column of a project board (Gitea >= 28.0.0). " +
			"Import with `user/<project_id>/<id>`, `org/<org>/<project_id>/<id>` or `repo/<owner>/<repo>/<project_id>/<id>`.",
	}
}
