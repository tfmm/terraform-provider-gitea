package gitea

import (
	"context"
	"fmt"
	"strconv"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

const (
	tagProtectionPatternField = "name_pattern"
	tagProtectionUsersField   = "whitelist_usernames"
	tagProtectionTeamsField   = "whitelist_teams"
)

type tagProtectionOption struct {
	NamePattern        string   `json:"name_pattern"`
	WhitelistUsernames []string `json:"whitelist_usernames"`
	WhitelistTeams     []string `json:"whitelist_teams"`
}

type tagProtectionResponse struct {
	ID                 int64    `json:"id"`
	NamePattern        string   `json:"name_pattern"`
	WhitelistUsernames []string `json:"whitelist_usernames"`
	WhitelistTeams     []string `json:"whitelist_teams"`
	CreatedAt          string   `json:"created_at"`
	UpdatedAt          string   `json:"updated_at"`
}

func stringSetToSlice(d interface{ Get(string) interface{} }, field string) []string {
	out := []string{}
	if set, ok := d.Get(field).(*schema.Set); ok {
		for _, v := range set.List() {
			out = append(out, v.(string))
		}
	}
	return out
}

func buildTagProtectionOption(d *schema.ResourceData) tagProtectionOption {
	return tagProtectionOption{
		NamePattern:        d.Get(tagProtectionPatternField).(string),
		WhitelistUsernames: stringSetToSlice(d, tagProtectionUsersField),
		WhitelistTeams:     stringSetToSlice(d, tagProtectionTeamsField),
	}
}

func setTagProtectionData(d *schema.ResourceData, owner, repo string, tp *tagProtectionResponse) error {
	d.SetId(buildThreePartID(owner, repo, strconv.FormatInt(tp.ID, 10)))
	for k, v := range map[string]interface{}{
		repositoryOwnerField:      owner,
		repositoryNameField:       repo,
		tagProtectionPatternField: tp.NamePattern,
		tagProtectionUsersField:   tp.WhitelistUsernames,
		tagProtectionTeamsField:   tp.WhitelistTeams,
		createdAtField:            tp.CreatedAt,
		updatedAtField:            tp.UpdatedAt,
	} {
		if err := d.Set(k, v); err != nil {
			return err
		}
	}
	return nil
}

func tagProtectionPath(d *schema.ResourceData) (owner, repo, path string, err error) {
	owner, repo, rawID, err := parseThreePartID(d.Id(), "owner", "repository", "id")
	if err != nil {
		return "", "", "", err
	}
	if _, err := strconv.ParseInt(rawID, 10, 64); err != nil {
		return "", "", "", fmt.Errorf("invalid tag protection id %q: %w", rawID, err)
	}
	return owner, repo, fmt.Sprintf("%s/tag_protections/%s", repoPath(owner, repo), rawID), nil
}

func resourceTagProtectionCreate(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	client := meta.(*GiteaClient)
	owner := d.Get(repositoryOwnerField).(string)
	repo := d.Get(repositoryNameField).(string)

	var tp tagProtectionResponse
	if err := client.rawJSON("POST", repoPath(owner, repo)+"/tag_protections", buildTagProtectionOption(d), &tp); err != nil {
		return diag.FromErr(err)
	}
	return diag.FromErr(setTagProtectionData(d, owner, repo, &tp))
}

func resourceTagProtectionRead(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	client := meta.(*GiteaClient)
	owner, repo, path, err := tagProtectionPath(d)
	if err != nil {
		return diag.FromErr(err)
	}

	var tp tagProtectionResponse
	if err := client.rawJSON("GET", path, nil, &tp); err != nil {
		if isRawNotFound(err) {
			d.SetId("")
			return nil
		}
		return diag.FromErr(err)
	}
	return diag.FromErr(setTagProtectionData(d, owner, repo, &tp))
}

func resourceTagProtectionUpdate(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	client := meta.(*GiteaClient)
	owner, repo, path, err := tagProtectionPath(d)
	if err != nil {
		return diag.FromErr(err)
	}

	var tp tagProtectionResponse
	if err := client.rawJSON("PATCH", path, buildTagProtectionOption(d), &tp); err != nil {
		return diag.FromErr(err)
	}
	return diag.FromErr(setTagProtectionData(d, owner, repo, &tp))
}

func resourceTagProtectionDelete(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	client := meta.(*GiteaClient)
	_, _, path, err := tagProtectionPath(d)
	if err != nil {
		return diag.FromErr(err)
	}
	if err := client.rawJSON("DELETE", path, nil, nil); err != nil && !isRawNotFound(err) {
		return diag.FromErr(err)
	}
	return nil
}

func resourceGiteaRepositoryTagProtection() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceTagProtectionCreate,
		ReadContext:   resourceTagProtectionRead,
		UpdateContext: resourceTagProtectionUpdate,
		DeleteContext: resourceTagProtectionDelete,
		Importer: &schema.ResourceImporter{
			StateContext: schema.ImportStatePassthroughContext,
		},
		Schema: mergeSchemaMaps(repositoryIdentitySchema(), map[string]*schema.Schema{
			tagProtectionPatternField: {
				Type:        schema.TypeString,
				Required:    true,
				Description: "The pattern (glob or `/regex/`) matching the tag names to protect.",
			},
			tagProtectionUsersField: {
				Type:        schema.TypeSet,
				Optional:    true,
				Elem:        &schema.Schema{Type: schema.TypeString},
				Description: "Usernames allowed to create and delete the protected tags.",
			},
			tagProtectionTeamsField: {
				Type:        schema.TypeSet,
				Optional:    true,
				Elem:        &schema.Schema{Type: schema.TypeString},
				Description: "Team names allowed to create and delete the protected tags.",
			},
			createdAtField: {Type: schema.TypeString, Computed: true, Description: "Creation timestamp."},
			updatedAtField: {Type: schema.TypeString, Computed: true, Description: "Last update timestamp."},
		}),
		Description: "`gitea_repository_tag_protection` manages a tag protection rule of a repository. " +
			"Import with `<owner>:<repository>:<id>`.",
	}
}
