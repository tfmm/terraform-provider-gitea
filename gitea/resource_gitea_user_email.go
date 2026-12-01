package gitea

import (
	"context"
	"strings"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

type emailListOption struct {
	Emails []string `json:"emails"`
}

type emailResponse struct {
	Email    string `json:"email"`
	Primary  bool   `json:"primary"`
	Verified bool   `json:"verified"`
}

func readUserEmail(d *schema.ResourceData, meta interface{}) (*emailResponse, error) {
	client := meta.(*GiteaClient)
	var emails []emailResponse
	if err := client.rawJSON("GET", "/user/emails", nil, &emails); err != nil {
		return nil, err
	}
	for i := range emails {
		if strings.EqualFold(emails[i].Email, d.Id()) {
			return &emails[i], nil
		}
	}
	return nil, nil
}

func resourceUserEmailCreate(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	client := meta.(*GiteaClient)
	email := d.Get("email").(string)
	if err := client.rawJSON("POST", "/user/emails", emailListOption{Emails: []string{email}}, nil); err != nil {
		return diag.FromErr(err)
	}
	d.SetId(email)
	return resourceUserEmailRead(ctx, d, meta)
}

func resourceUserEmailRead(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	email, err := readUserEmail(d, meta)
	if err != nil {
		return diag.FromErr(err)
	}
	if email == nil {
		d.SetId("")
		return nil
	}
	for k, v := range map[string]interface{}{
		"email":    email.Email,
		"primary":  email.Primary,
		"verified": email.Verified,
	} {
		if err := d.Set(k, v); err != nil {
			return diag.FromErr(err)
		}
	}
	return nil
}

func resourceUserEmailDelete(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	client := meta.(*GiteaClient)
	if err := client.rawJSON("DELETE", "/user/emails", emailListOption{Emails: []string{d.Id()}}, nil); err != nil && !isRawNotFound(err) {
		return diag.FromErr(err)
	}
	return nil
}

func resourceGiteaUserEmail() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceUserEmailCreate,
		ReadContext:   resourceUserEmailRead,
		DeleteContext: resourceUserEmailDelete,
		Importer: &schema.ResourceImporter{
			StateContext: schema.ImportStatePassthroughContext,
		},
		Schema: map[string]*schema.Schema{
			"email": {
				Type:        schema.TypeString,
				Required:    true,
				ForceNew:    true,
				Description: "The email address to add to the authenticated user.",
			},
			"primary":  {Type: schema.TypeBool, Computed: true, Description: "Whether this is the primary address."},
			"verified": {Type: schema.TypeBool, Computed: true, Description: "Whether the address is verified."},
		},
		Description: "`gitea_user_email` adds an email address to the authenticated user. Import with the email address.",
	}
}
