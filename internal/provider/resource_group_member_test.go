package provider

import (
	"fmt"
	"os"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestParseGroupMemberID(t *testing.T) {
	groupName, username, err := parseGroupMemberID("developers/alice")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if groupName != "developers" || username != "alice" {
		t.Errorf("got (%q, %q), want (%q, %q)", groupName, username, "developers", "alice")
	}

	for _, bad := range []string{"", "developers", "developers/", "/alice", "a/b/c"} {
		if _, _, err := parseGroupMemberID(bad); err == nil {
			t.Errorf("parseGroupMemberID(%q): expected an error, got nil", bad)
		}
	}
}

// TestAccGroupMemberResource exercises the confluencedc_group_member
// resource's lifecycle (create, read, import) against a real Confluence
// Data Center instance. In addition to the usual TF_ACC/testAccPreCheck
// gating, it requires CONFLUENCE_TEST_USERNAME to name an existing user,
// since this provider doesn't manage users itself.
func TestAccGroupMemberResource(t *testing.T) {
	username := os.Getenv("CONFLUENCE_TEST_USERNAME")
	if os.Getenv("TF_ACC") != "" && username == "" {
		t.Skip("CONFLUENCE_TEST_USERNAME must be set to an existing user to run this acceptance test")
	}
	groupName := "tf-acc-test-group-member"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccGroupMemberResourceConfig(groupName, username),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("confluencedc_group_member.test", "group_name", groupName),
					resource.TestCheckResourceAttr("confluencedc_group_member.test", "username", username),
					resource.TestCheckResourceAttr("confluencedc_group_member.test", "id", groupName+"/"+username),
				),
			},
			{
				ResourceName:      "confluencedc_group_member.test",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func testAccGroupMemberResourceConfig(groupName, username string) string {
	return fmt.Sprintf(`
resource "confluencedc_group" "test" {
  name = %[1]q
}

resource "confluencedc_group_member" "test" {
  group_name = confluencedc_group.test.name
  username   = %[2]q
}
`, groupName, username)
}
