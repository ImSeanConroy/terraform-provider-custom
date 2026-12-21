# Terraform Provider Custom

Custom Terraform provider designed to interact with a custom API.

## Install Locally

Use Terraform's [development overrides](https://developer.hashicorp.com/terraform/cli/config/config-file#development-overrides-for-provider-developers) to run a local build of the provider without publishing it to a registry.

1. Build and install the provider binary from the root of this repository:
```shell
go install .
```

2. Find the directory the binary was installed to. This is `GOBIN` if set, otherwise the `bin` directory inside `GOPATH`:
```shell
go env GOBIN GOPATH
```

1. Add a `dev_overrides` block to `~/.terraformrc`, creating the file if needed:
```hcl
provider_installation {
  dev_overrides {
    "hashicorp/custom" = "/Users/<username>/go/bin"
  }

  # Install all other providers from their registries as normal.
  direct {}
}
```

4. Reference the provider in a Terraform configuration. The `source` must match the address in `dev_overrides`:

```hcl
terraform {
  required_providers {
    custom = {
      source = "hashicorp/custom"
    }
  }
}

provider "custom" {
  host  = "http://localhost:3000"
  token = "<token>"
}
```

`host` and `token` can also be set with the `CUSTOM_HOST` and `CUSTOM_TOKEN` environment variables.

5. Skip `terraform init` and run a plan directly:

```shell
terraform plan
```

Terraform prints a `Provider development overrides are in effect` warning, confirming the local build is in use.

After changing the provider, run `go install .` again to pick up the changes. To stop using the local build, remove the `dev_overrides` entry.

> **Note:** `terraform init` is only needed if the configuration also uses other providers, modules or a backend. Recent Terraform versions skip overridden providers during `init`; older versions may fail trying to find this provider in the registry.

## Run Tests

The acceptance tests cover the provider only. They need the `terraform` CLI but not the API, as requests go to an in-memory fake defined in `internal/provider/provider_test.go`.

```
cd internal/provider && TF_ACC=1 go test -v .
```

## Generate Documentation
```
go install . && cd tools && go generate ./...
```

With `dev_overrides` set, the docs are generated from the installed binary, so run `go install .` first or they will describe an old build.