# This file is maintained automatically by "terraform init".
# Manual edits may be lost in future updates.

provider "registry.terraform.io/hashicorp/aws" {
  version     = "6.31.0"
  constraints = ">= 5.0.0, ~> 6.31"
  hashes = [
    "h1:8ylMF1VIXmf5Dc2Ew5BGOx+T1jblHB0Ik6nzxWxuu2Y=",
    "zh:0184b83f61dfb2f90f051d6a10e85d554809eb7dec13c49000bc884cfd1e956d",
    "zh:16f76019ad67f0dfafea2c65b17bd1aa289cb5c275521df71337e23b08af6fec",
  ]
}

provider "registry.opentofu.org/hashicorp/random" {
  version = "3.7.2"
  hashes = [
    "h1:0hcNr59VEJbhZYwuDE/ysmyTS0evkfcLarlni+zATPM=",
    "h1:KG4NuIBl1mRWU0KD/BGfCi1YN/j3F7H4YgeeM7iSdNs=",
    "h2:reserved-for-a-later-scheme",
  ]
}

provider "tf.example.com/acme/internal" {
  version = "0.4.1"
}

# A second lock for the same provider is rejected by Terraform; the first is kept.
provider "registry.terraform.io/hashicorp/aws" {
  version = "1.0.0"
}

provider "terraform.io/builtin/terraform" {
  version = "1.0.0"
}

provider "user:s3cret@tf.example.com/acme/leak" {
  version = "1.0.0"
}

provider "registry.terraform.io/HashiCorp/Null" {
  version = "3.2.0"
}

provider "registry.terraform.io/hashicorp/local" {
  constraints = "~> 2.0"
}

module "vpc" {
  version = "5.0.0"
}
