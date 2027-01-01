terraform {
  required_providers {
    google = {
      source  = "hashicorp/google"
      version = ">= 6.0"
    }
  }
}

module "bucket" {
  source  = "terraform-google-modules/cloud-storage/google"
  version = "~> 9.0"
}
