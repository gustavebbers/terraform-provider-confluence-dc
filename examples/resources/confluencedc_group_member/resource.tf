resource "confluencedc_group" "developers" {
  name = "developers"
}

# Adds the existing user "alice" to the "developers" group. Other members
# of the group are left untouched.
resource "confluencedc_group_member" "alice_developers" {
  group_name = confluencedc_group.developers.name
  username   = "alice"
}
