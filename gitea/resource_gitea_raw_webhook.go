package gitea

import (
	"context"
	"fmt"
	"strconv"

	"code.gitea.io/sdk/gitea"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

// The SDK has no bindings for system (/admin/hooks) or user (/user/hooks)
// webhooks. They share the hook payload with organisation webhooks, so these
// resources reuse the org webhook schema and config builder and only differ
// in the endpoint they talk to.

func rawWebhookResource(basePath, description string) *schema.Resource {
	hookSchema := resourceGiteaOrgWebhook().Schema
	delete(hookSchema, orgWebhookOrg)

	read := func(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
		client := meta.(*GiteaClient)
		var hook gitea.Hook
		if err := client.rawJSON("GET", fmt.Sprintf("%s/%s", basePath, d.Id()), nil, &hook); err != nil {
			if isRawNotFound(err) {
				d.SetId("")
				return nil
			}
			return diag.FromErr(err)
		}
		return diag.FromErr(setOrgWebhookData("", &hook, d))
	}

	return &schema.Resource{
		CreateContext: func(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
			client := meta.(*GiteaClient)
			opt := gitea.CreateHookOption{
				Type:                gitea.HookType(d.Get(orgWebhookType).(string)),
				Config:              buildOrgWebhookConfigMap(d),
				Events:              extractEvents(d),
				BranchFilter:        d.Get(orgWebhookBranchFilter).(string),
				Active:              d.Get(orgWebhookActive).(bool),
				AuthorizationHeader: d.Get(orgWebhookAuthorizationHeader).(string),
			}
			var hook gitea.Hook
			if err := client.rawJSON("POST", basePath, opt, &hook); err != nil {
				return diag.FromErr(err)
			}
			return diag.FromErr(setOrgWebhookData("", &hook, d))
		},
		ReadContext: read,
		UpdateContext: func(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
			client := meta.(*GiteaClient)
			active := d.Get(orgWebhookActive).(bool)
			opt := gitea.EditHookOption{
				Config:              buildOrgWebhookConfigMap(d),
				Events:              extractEvents(d),
				BranchFilter:        d.Get(orgWebhookBranchFilter).(string),
				Active:              &active,
				AuthorizationHeader: d.Get(orgWebhookAuthorizationHeader).(string),
			}
			if err := client.rawJSON("PATCH", fmt.Sprintf("%s/%s", basePath, d.Id()), opt, nil); err != nil {
				return diag.FromErr(err)
			}
			return read(ctx, d, meta)
		},
		DeleteContext: func(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
			client := meta.(*GiteaClient)
			id, err := strconv.ParseInt(d.Id(), 10, 64)
			if err != nil {
				return diag.FromErr(err)
			}
			if err := client.rawJSON("DELETE", fmt.Sprintf("%s/%d", basePath, id), nil, nil); err != nil && !isRawNotFound(err) {
				return diag.FromErr(err)
			}
			return nil
		},
		Importer: &schema.ResourceImporter{
			StateContext: schema.ImportStatePassthroughContext,
		},
		Schema:      hookSchema,
		Description: description,
	}
}

func resourceGiteaAdminWebhook() *schema.Resource {
	return rawWebhookResource("/admin/hooks",
		"`gitea_admin_webhook` manages a system webhook, which fires for every repository on the instance. Requires an admin token. Import with the numeric webhook ID.")
}

func resourceGiteaUserWebhook() *schema.Resource {
	return rawWebhookResource("/user/hooks",
		"`gitea_user_webhook` manages a webhook of the authenticated user, which fires for all of the user's repositories. Import with the numeric webhook ID.")
}
