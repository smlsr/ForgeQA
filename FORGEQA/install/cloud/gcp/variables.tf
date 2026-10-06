variable "project_id" {} variable "region" { default = "us-east1" } variable "zone" { default = "us-east1-b" }
variable "name" { default = "forge-qa" } variable "network" { default = "default" } variable "subnetwork" { default = null }
variable "machine_type" { default = "n2-standard-8" } variable "disk_gb" { default = 200 }
variable "allowed_cidrs" { type = list(string); default = ["0.0.0.0/0"] }   # restrict to office/VPN CIDRs
variable "service_account_email" { default = null }
variable "installer_repo" { default = "https://github.com/ttec/forge.git" }  # the repo holding install/ (this folder)
variable "mode" { default = "compose" } variable "version" { default = "latest" } variable "with_profiles" { default = "" }
variable "domain" { default = "" } variable "tls" { default = false } variable "port" { default = 8080 }
variable "jira_base_url" {} variable "jira_user" {} variable "jira_token" { sensitive = true } variable "github_token" { sensitive = true }
variable "model_endpoint" {} variable "model_key" { sensitive = true; default = "" } variable "model_default" { default = "anthropic/claude-sonnet-4-6" }
variable "project_key" {} variable "repo_url" {} variable "admin_email" {}
