terraform {
  required_version = ">= 1.5"

  required_providers {
    aws = {
      source                = "hashicorp/aws"
      version               = ">= 5.0, < 7.0"
      configuration_aliases = [aws.east]
    }
    azapi = {
      source  = "Azure/azapi"
      version = "~> 2.0"
    }
    random = "~> 3.6"
    tls = {
      version = ">= 4.0"
    }
    internal = {
      source = "tf.example.com/acme/internal"
    }
    terraform = {
      source = "terraform.io/builtin/terraform"
    }
  }
}

module "vpc" {
  source  = "terraform-aws-modules/vpc/aws"
  version = "~> 5.8"

  name = "main-${var.env}"
}

module "consul_cluster" {
  source  = "hashicorp/consul/aws//modules/consul-cluster"
  version = "0.11.0"
}

module "private" {
  source  = "app.terraform.io/example-corp/k8s-cluster/azurerm"
  version = "1.1.0"
}

module "network" {
  source  = "git::https://deploy:s3cret@example.com/infra/network.git//modules/vpc?ref=v1.2.0&depth=1"
  version = "1.0.0"
}

module "ssh_key" {
  source = "git::ssh://git@example.com/infra/storage.git?ref=main&sshkey=c2VjcmV0"
}

module "scp" {
  source = "git@github.com:example/scp-module.git?ref=51d462976d84fdea54b47d80dcabbf680badcdb8"
}

module "github" {
  source = "github.com/example/terraform-modules//consul?ref=v0.1.0"
}

module "bitbucket" {
  source = "bitbucket.org/example/terraform-module"
}

module "local" {
  source = "./modules/app"
}

module "archive" {
  source = "https://example.com/vpc-module.zip?archive=zip&token=s3cret"
}

module "s3" {
  source = "s3::https://s3-eu-west-1.amazonaws.com/examplecorp-terraform-modules/vpc.zip?aws_access_key_secret=s3cret"
}

module "dynamic" {
  source = var.module_source
}

resource "aws_instance" "web" {
  ami       = data.aws_ami.ubuntu.id
  user_data = <<-EOT
    #!/bin/bash
    echo "module \"fake\" { source = \"nope/nope/nope\" }"
  EOT
  tags = {
    Name = "web-${lookup(var.names, "web", "default")}"
  }
}
