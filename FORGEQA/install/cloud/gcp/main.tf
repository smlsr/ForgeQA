# Single-VM forge-qa on GCP (compose or all-in-one). For GKE, use install.sh --mode k8s --kubeconfig against a cluster from forge-infra (I-012).
terraform { required_version = ">= 1.6"; required_providers { google = { source = "hashicorp/google", version = ">= 5.0" } } }
provider "google" { project = var.project_id; region = var.region; zone = var.zone }

resource "google_compute_address" "qa" { name = "${var.name}-ip" }

resource "google_compute_firewall" "qa" {
  name    = "${var.name}-fw"
  network = var.network
  allow { protocol = "tcp"; ports = var.tls ? ["22", "80", "443"] : ["22", tostring(var.port)] }
  source_ranges = var.allowed_cidrs
  target_tags   = [var.name]
}

resource "google_compute_instance" "qa" {
  name         = var.name
  machine_type = var.machine_type            # n2-standard-8 (16 GB) minimum; n2-standard-16 for parallel Playwright runs
  tags         = [var.name]
  boot_disk { initialize_params { image = "ubuntu-os-cloud/ubuntu-2404-lts-amd64"; size = var.disk_gb; type = "pd-balanced" } }
  network_interface { network = var.network; subnetwork = var.subnetwork; access_config { nat_ip = google_compute_address.qa.address } }
  service_account { email = var.service_account_email; scopes = ["cloud-platform"] }
  metadata = {
    user-data = templatefile("${path.module}/../cloud-init/forge-qa.yaml", {
      installer_repo = var.installer_repo, mode = var.mode, version = var.version, with_profiles = var.with_profiles,
      domain_flag = var.domain != "" ? "--domain ${var.domain}" : "", tls_flag = var.tls ? "--tls" : "",
      jira_base_url = var.jira_base_url, jira_user = var.jira_user, jira_token = var.jira_token, github_token = var.github_token,
      model_endpoint = var.model_endpoint, model_key = var.model_key, model_default = var.model_default,
      project_key = var.project_key, repo_url = var.repo_url, admin_email = var.admin_email
    })
  }
  allow_stopping_for_update = true
}

output "ip"          { value = google_compute_address.qa.address }
output "console_url" { value = var.domain != "" ? "https://${var.domain}" : "http://${google_compute_address.qa.address}:${var.port}" }
output "next_steps"  { value = "Point DNS ${var.domain} → ${google_compute_address.qa.address} (if --tls); ssh and read /opt/forge-qa/config/.env for the admin token; run: sudo journalctl -u forge-qa -f" }
