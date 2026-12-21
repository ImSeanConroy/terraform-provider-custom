# Copyright (c) HashiCorp, Inc.
# SPDX-License-Identifier: MPL-2.0

terraform {
  required_providers {
    custom = {
      source = "hashicorp/custom"
    }
  }
}

provider "custom" {
  host  = "http://localhost:3000"
  token = "EXAMPLE"
}

resource "custom_task" "example" {
  title = "Example"
  complete = false
}