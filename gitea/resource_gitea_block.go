package gitea

import (
	"context"
	"fmt"
	"net/url"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

const (
	blockUsernameField = "username"
	blockNoteField     = "note"
)

// blockResource builds a resource blocking a user from an account. The block
// endpoint answers 204 when the user is blocked and 404 when not.
func blockResource(kind string, identity map[string]*schema.Schema, base func(d *schema.ResourceData) string, id func(d *schema.ResourceData) string) *schema.Resource {
	target := func(d *schema.ResourceData) string {
		return fmt.Sprintf("%s/%s", base(d), esc(d.Get(blockUsernameField).(string)))
	}

	return &schema.Resource{
		CreateContext: func(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
			client := meta.(*GiteaClient)
			path := target(d)
			if note := d.Get(blockNoteField).(string); note != "" {
				path += "?note=" + url.QueryEscape(note)
			}
			if err := client.rawJSON("PUT", path, nil, nil); err != nil {
				return diag.FromErr(err)
			}
			d.SetId(id(d))
			return nil
		},
		ReadContext: func(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
			client := meta.(*GiteaClient)
			if err := client.rawJSON("GET", target(d), nil, nil); err != nil {
				if isRawNotFound(err) {
					d.SetId("")
					return nil
				}
				return diag.FromErr(err)
			}
			return nil
		},
		DeleteContext: func(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
			client := meta.(*GiteaClient)
			if err := client.rawJSON("DELETE", target(d), nil, nil); err != nil && !isRawNotFound(err) {
				return diag.FromErr(err)
			}
			return nil
		},
		Schema: mergeSchemaMaps(identity, map[string]*schema.Schema{
			blockUsernameField: {
				Type:        schema.TypeString,
				Required:    true,
				ForceNew:    true,
				Description: "The user to block.",
			},
			blockNoteField: {
				Type:        schema.TypeString,
				Optional:    true,
				ForceNew:    true,
				Description: "Optional reason for the block. Gitea does not return it, so it is not refreshed.",
			},
		}),
		Description: kind,
	}
}

func resourceGiteaOrgBlock() *schema.Resource {
	r := blockResource("`gitea_org_block` blocks a user from an organisation.",
		map[string]*schema.Schema{
			actionOrgField: {Type: schema.TypeString, Required: true, ForceNew: true, Description: "The organisation name."},
		},
		func(d *schema.ResourceData) string {
			return fmt.Sprintf("/orgs/%s/blocks", esc(d.Get(actionOrgField).(string)))
		},
		func(d *schema.ResourceData) string {
			return buildTwoPartID(d.Get(actionOrgField).(string), d.Get(blockUsernameField).(string))
		})
	r.Importer = &schema.ResourceImporter{
		StateContext: func(ctx context.Context, d *schema.ResourceData, meta interface{}) ([]*schema.ResourceData, error) {
			org, user, err := parseTwoPartID(d.Id(), "org", "username")
			if err != nil {
				return nil, err
			}
			if err := d.Set(actionOrgField, org); err != nil {
				return nil, err
			}
			return []*schema.ResourceData{d}, d.Set(blockUsernameField, user)
		},
	}
	return r
}

func resourceGiteaUserBlock() *schema.Resource {
	r := blockResource("`gitea_user_block` blocks a user from interacting with the authenticated user.",
		map[string]*schema.Schema{},
		func(d *schema.ResourceData) string { return "/user/blocks" },
		func(d *schema.ResourceData) string { return d.Get(blockUsernameField).(string) })
	r.Importer = &schema.ResourceImporter{
		StateContext: func(ctx context.Context, d *schema.ResourceData, meta interface{}) ([]*schema.ResourceData, error) {
			return []*schema.ResourceData{d}, d.Set(blockUsernameField, d.Id())
		},
	}
	return r
}
