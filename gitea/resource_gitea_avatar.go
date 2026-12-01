package gitea

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

// Gitea only lets avatars be set and deleted, never read back as image data,
// so these resources cannot detect out-of-band changes to the image.

const avatarImageField = "image_base64"

type avatarOption struct {
	Image string `json:"image"`
}

// avatarResource builds an avatar resource for an owner kind. path derives the
// API avatar endpoint from the resource data; id derives the resource ID.
func avatarResource(kind string, identity map[string]*schema.Schema, path func(d *schema.ResourceData) string, id func(d *schema.ResourceData) string) *schema.Resource {
	apply := func(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
		client := meta.(*GiteaClient)
		if err := client.rawJSON("POST", path(d), avatarOption{Image: d.Get(avatarImageField).(string)}, nil); err != nil {
			return diag.FromErr(err)
		}
		d.SetId(id(d))
		return nil
	}

	return &schema.Resource{
		CreateContext: apply,
		UpdateContext: apply,
		ReadContext: func(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
			return nil
		},
		DeleteContext: func(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
			client := meta.(*GiteaClient)
			if err := client.rawJSON("DELETE", path(d), nil, nil); err != nil && !isRawNotFound(err) {
				return diag.FromErr(err)
			}
			return nil
		},
		Schema: mergeSchemaMaps(identity, map[string]*schema.Schema{
			avatarImageField: {
				Type:        schema.TypeString,
				Required:    true,
				Description: "The base64 encoded image, e.g. `filebase64(\"avatar.png\")`.",
			},
		}),
		Description: fmt.Sprintf("`%s` sets the avatar. Destroying the resource deletes the avatar. "+
			"Gitea cannot return the stored image, so out-of-band changes are not detected.", kind),
	}
}

func resourceGiteaRepositoryAvatar() *schema.Resource {
	return avatarResource("gitea_repository_avatar", repositoryIdentitySchema(),
		func(d *schema.ResourceData) string {
			return repoPath(d.Get(repositoryOwnerField).(string), d.Get(repositoryNameField).(string)) + "/avatar"
		},
		func(d *schema.ResourceData) string {
			return buildTwoPartID(d.Get(repositoryOwnerField).(string), d.Get(repositoryNameField).(string))
		})
}

func resourceGiteaOrgAvatar() *schema.Resource {
	return avatarResource("gitea_org_avatar", map[string]*schema.Schema{
		actionOrgField: {Type: schema.TypeString, Required: true, ForceNew: true, Description: "The organisation name."},
	},
		func(d *schema.ResourceData) string {
			return fmt.Sprintf("/orgs/%s/avatar", esc(d.Get(actionOrgField).(string)))
		},
		func(d *schema.ResourceData) string { return d.Get(actionOrgField).(string) })
}

func resourceGiteaUserAvatar() *schema.Resource {
	return avatarResource("gitea_user_avatar", map[string]*schema.Schema{},
		func(d *schema.ResourceData) string { return "/user/avatar" },
		func(d *schema.ResourceData) string { return "user" })
}
