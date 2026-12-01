package gitea

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

const badgeSlugsField = "badge_slugs"

type badgeOption struct {
	BadgeSlugs []string `json:"badge_slugs"`
}

type badgeResponse struct {
	Slug string `json:"slug"`
}

func badgesPath(username string) string {
	return fmt.Sprintf("/admin/users/%s/badges", esc(username))
}

func resourceUserBadgeCreate(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	client := meta.(*GiteaClient)
	username := d.Get(blockUsernameField).(string)
	if slugs := stringSetToSlice(d, badgeSlugsField); len(slugs) > 0 {
		if err := client.rawJSON("POST", badgesPath(username), badgeOption{BadgeSlugs: slugs}, nil); err != nil {
			return diag.FromErr(err)
		}
	}
	d.SetId(username)
	return resourceUserBadgeRead(ctx, d, meta)
}

func resourceUserBadgeRead(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	client := meta.(*GiteaClient)
	var badges []badgeResponse
	if err := client.rawJSON("GET", badgesPath(d.Id()), nil, &badges); err != nil {
		if isRawNotFound(err) {
			d.SetId("")
			return nil
		}
		return diag.FromErr(err)
	}

	// Only badges managed by this resource are tracked, so badges granted
	// elsewhere don't show up as drift. On import there is nothing managed
	// yet, so every badge the user holds is adopted.
	managed := map[string]bool{}
	for _, s := range stringSetToSlice(d, badgeSlugsField) {
		managed[s] = true
	}
	slugs := []string{}
	for _, b := range badges {
		if len(managed) == 0 || managed[b.Slug] {
			slugs = append(slugs, b.Slug)
		}
	}
	if err := d.Set(blockUsernameField, d.Id()); err != nil {
		return diag.FromErr(err)
	}
	return diag.FromErr(d.Set(badgeSlugsField, slugs))
}

func resourceUserBadgeUpdate(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	client := meta.(*GiteaClient)
	oldRaw, newRaw := d.GetChange(badgeSlugsField)
	oldSet, newSet := oldRaw.(*schema.Set), newRaw.(*schema.Set)

	toStrings := func(s *schema.Set) []string {
		out := []string{}
		for _, v := range s.List() {
			out = append(out, v.(string))
		}
		return out
	}
	if removed := toStrings(oldSet.Difference(newSet)); len(removed) > 0 {
		if err := client.rawJSON("DELETE", badgesPath(d.Id()), badgeOption{BadgeSlugs: removed}, nil); err != nil {
			return diag.FromErr(err)
		}
	}
	if added := toStrings(newSet.Difference(oldSet)); len(added) > 0 {
		if err := client.rawJSON("POST", badgesPath(d.Id()), badgeOption{BadgeSlugs: added}, nil); err != nil {
			return diag.FromErr(err)
		}
	}
	return resourceUserBadgeRead(ctx, d, meta)
}

func resourceUserBadgeDelete(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	client := meta.(*GiteaClient)
	slugs := stringSetToSlice(d, badgeSlugsField)
	if len(slugs) == 0 {
		return nil
	}
	if err := client.rawJSON("DELETE", badgesPath(d.Id()), badgeOption{BadgeSlugs: slugs}, nil); err != nil && !isRawNotFound(err) {
		return diag.FromErr(err)
	}
	return nil
}

func resourceGiteaUserBadge() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceUserBadgeCreate,
		ReadContext:   resourceUserBadgeRead,
		UpdateContext: resourceUserBadgeUpdate,
		DeleteContext: resourceUserBadgeDelete,
		Importer: &schema.ResourceImporter{
			StateContext: schema.ImportStatePassthroughContext,
		},
		Schema: map[string]*schema.Schema{
			blockUsernameField: {
				Type:        schema.TypeString,
				Required:    true,
				ForceNew:    true,
				Description: "The user to award the badges to.",
			},
			badgeSlugsField: {
				Type:        schema.TypeSet,
				Required:    true,
				Elem:        &schema.Schema{Type: schema.TypeString},
				Description: "Slugs of the badges to award. Badges must already exist on the instance.",
			},
		},
		Description: "`gitea_user_badge` awards badges to a user (admin only). Only the listed badges are managed; " +
			"badges awarded by other means are left alone. Import with the username to adopt all of the user's badges.",
	}
}
