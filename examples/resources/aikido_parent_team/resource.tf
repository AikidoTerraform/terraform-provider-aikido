resource "aikido_team" "platform" {
  name = "Platform"
}

resource "aikido_team" "product" {
  name = "Product"
}

resource "aikido_parent_team" "engineering" {
  name           = "Engineering"
  child_team_ids = [
    tonumber(aikido_team.platform.id),
    tonumber(aikido_team.product.id),
  ]
}

# GitHub teams can be children, but their hierarchy is managed in Aikido.
data "aikido_teams" "github_security" {
  name            = "Security"
  external_source = "github"
}

resource "aikido_parent_team" "security" {
  name           = "Security overview"
  child_team_ids = data.aikido_teams.github_security.ids

  lifecycle {
    precondition {
      condition     = length(data.aikido_teams.github_security.ids) > 0
      error_message = "No matching GitHub team was found. Refusing to clear the parent team's children."
    }
  }
}
