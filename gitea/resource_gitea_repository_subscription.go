package gitea

import (
	"context"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

type watchInfo struct {
	Subscribed bool `json:"subscribed"`
	Ignored    bool `json:"ignored"`
}

func resourceSubscriptionCreate(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	client := meta.(*GiteaClient)
	owner := d.Get(repositoryOwnerField).(string)
	repo := d.Get(repositoryNameField).(string)

	if err := client.rawJSON("PUT", repoPath(owner, repo)+"/subscription", nil, nil); err != nil {
		return diag.FromErr(err)
	}
	d.SetId(buildTwoPartID(owner, repo))
	return nil
}

func resourceSubscriptionRead(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	client := meta.(*GiteaClient)
	owner, repo, err := parseTwoPartID(d.Id(), "owner", "repository")
	if err != nil {
		return diag.FromErr(err)
	}

	var info watchInfo
	if err := client.rawJSON("GET", repoPath(owner, repo)+"/subscription", nil, &info); err != nil {
		if isRawNotFound(err) {
			d.SetId("")
			return nil
		}
		return diag.FromErr(err)
	}
	if !info.Subscribed {
		d.SetId("")
		return nil
	}
	if err := d.Set(repositoryOwnerField, owner); err != nil {
		return diag.FromErr(err)
	}
	return diag.FromErr(d.Set(repositoryNameField, repo))
}

func resourceSubscriptionDelete(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	client := meta.(*GiteaClient)
	owner, repo, err := parseTwoPartID(d.Id(), "owner", "repository")
	if err != nil {
		return diag.FromErr(err)
	}
	if err := client.rawJSON("DELETE", repoPath(owner, repo)+"/subscription", nil, nil); err != nil && !isRawNotFound(err) {
		return diag.FromErr(err)
	}
	return nil
}

func resourceGiteaRepositorySubscription() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceSubscriptionCreate,
		ReadContext:   resourceSubscriptionRead,
		DeleteContext: resourceSubscriptionDelete,
		Importer: &schema.ResourceImporter{
			StateContext: schema.ImportStatePassthroughContext,
		},
		Schema:      repositoryIdentitySchema(),
		Description: "`gitea_repository_subscription` makes the authenticated user watch a repository. Import with `<owner>:<repository>`.",
	}
}
