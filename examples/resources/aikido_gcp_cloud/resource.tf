variable "gcp_access_key" {
  type      = string
  sensitive = true
}

# Connect a single GCP project. The access key can be a service-account key
# or a Workload Identity Federation configuration serialized as JSON.
resource "aikido_gcp_cloud" "production" {
  name        = "GCP production"
  project_id  = "my-production-project"
  access_key  = var.gcp_access_key
  environment = "production"
}

# Connect a GCP Organization through a management project.
resource "aikido_gcp_cloud" "organization" {
  name        = "GCP organization"
  project_id  = "aikido-management-project"
  access_key  = var.gcp_access_key
  environment = "mixed"

  organization = {
    organization_id        = "123456789012"
    included_folders       = ["production", "staging"]
    excluded_folders       = ["sandbox"]
    excluded_projects      = ["legacy-project"]
    container_scan_enabled = true
    vm_scan_enabled        = true
  }
}
