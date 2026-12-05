package provider

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

// TestAccWebhookResource exercises the confluencedc_webhook resource's full
// lifecycle (create, update, import) against a real Confluence Data Center
// instance (7.7+, administrator credentials). Like the other acceptance
// tests it is gated by TF_ACC=1 and testAccPreCheck.
func TestAccWebhookResource(t *testing.T) {
	name := "tf-acc-test-webhook"
	url := "https://sync.example.com/webhooks/confluence"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			// Create and Read testing.
			{
				Config: testAccWebhookResourceConfig(name, url, `["page_created", "page_updated", "page_removed"]`, true),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("confluencedc_webhook.test", "name", name),
					resource.TestCheckResourceAttr("confluencedc_webhook.test", "url", url),
					resource.TestCheckResourceAttr("confluencedc_webhook.test", "active", "true"),
					resource.TestCheckResourceAttr("confluencedc_webhook.test", "events.#", "3"),
					resource.TestCheckTypeSetElemAttr("confluencedc_webhook.test", "events.*", "page_updated"),
					resource.TestCheckResourceAttr("confluencedc_webhook.test", "secret", "tf-acc-secret"),
					resource.TestCheckResourceAttrSet("confluencedc_webhook.test", "id"),
				),
			},
			// Update testing.
			{
				Config: testAccWebhookResourceConfig(name, url, `["page_created"]`, false),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("confluencedc_webhook.test", "active", "false"),
					resource.TestCheckResourceAttr("confluencedc_webhook.test", "events.#", "1"),
					resource.TestCheckTypeSetElemAttr("confluencedc_webhook.test", "events.*", "page_created"),
				),
			},
			// ImportState testing. Confluence never returns the secret.
			{
				ResourceName:            "confluencedc_webhook.test",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"secret"},
			},
		},
	})
}

func testAccWebhookResourceConfig(name, url, events string, active bool) string {
	return fmt.Sprintf(`
resource "confluencedc_webhook" "test" {
  name   = %[1]q
  url    = %[2]q
  events = %[3]s
  active = %[4]t
  secret = "tf-acc-secret"
}
`, name, url, events, active)
}
