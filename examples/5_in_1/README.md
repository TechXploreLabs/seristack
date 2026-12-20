# 5-in-1 Example: OCI Object Storage Bucket (`oci_bucket`)

This example demonstrates **SeriStack's 5-in-1 workflow** using a single YAML stack definition (`opsyyamls/oci_bucket.yaml`) to fetch Oracle Cloud Infrastructure (OCI) Object Storage bucket metadata across five interfaces:

1. **CLI** — Run the stack directly from a terminal.
2. **HTTP** — Serve the stack as an endpoint (`GET`) with variable validation and JSON audit logging.
3. **MCP** — Expose the stack as an AI/IDE tool over `stdio`, `SSE`, or `streamableHTTP`.
4. **Terraform (Opsy)** — Read bucket data via the `TechXploreLabs/opsy` provider (`data "opsy_seristack"`).
5. **Ansible** — Invoke the stack from a playbook using `techxplorelabs.seristack.run`.

## Layout

```text
examples/5_in_1/
├── opsyyamls/
│   └── oci_bucket.yaml   # Stack definition (DATASOURCE)
├── main.tf               # Terraform Opsy provider + data source
├── playbook.yml          # Ansible playbook using techxplorelabs.seristack.run
└── README.md
```

## Prerequisites

- **SeriStack** installed (`brew install TechXploreLabs/tap/seristack` on macOS/Linux, or via the install scripts / GitHub Releases on `seristack.getsaas.in`).
- **OCI CLI** configured with a valid profile/security token (e.g. `~/.oci/config` on Linux/macOS or `C:/Users/<user>/.oci/config` on Windows).
- **`jq`** available on `PATH` (used to format the `{id, output}` JSON payload).
- **Terraform** + `TechXploreLabs/opsy` provider (for Terraform usage).
- **Ansible** + `techxplorelabs.seristack` collection (for Ansible usage).

## Stack Definition (`opsyyamls/oci_bucket.yaml`)

Defines a `DATASOURCE` stack (`method: GET`) with allow-listed/regex-validated variables (`namespace`, `name`, `region`, `config_path`) and returns `{ "id": "<namespace>/<name>", "output": { "bucket": ... } }`:

```yaml
stacks:
  - name: DATASOURCE
    count: 1
    description: this is to get the oci bucket information.
    method: GET
    vars:
      - name: namespace
        allowed_value: ["bm0fmmqpaonp"] # replace with your namespace
      - name: name
        allowed_regex: regex("^[a-zA-Z0-9._-]{1,256}$")
      - name: region
        allowed_value: ["ap-mumbai-1"]
      - name: config_path
        value: /home/sudharsane/.oci/config # or C:/Users/sudha/.oci/config
        allowed_value:
          - C:/Users/sudha/.oci/config
          - /home/sudharsane/.oci/config
    cmds:
      - |
        # unset OCI_CLI_AUTH
        CONFIG="--config-file {{.Vars.config_path}} --profile DEFAULT --auth security_token"

        cmd=(oci os bucket get --region {{.Vars.region}} --namespace {{.Vars.namespace}} --name {{.Vars.name}} $CONFIG)
        bucket_json="$("${cmd[@]}")" || exit 1

        jq -n \
          --arg id "{{.Vars.namespace}}/{{.Vars.name}}" \
          --argjson data_result "$bucket_json" \
          '{id: $id, output: {bucket: $data_result.data}}'
```

> **Note:** Update the `allowed_value` lists in `oci_bucket.yaml` to match your own namespace, region, and config path.

## Running All 5 Ways

### 1. CLI

Trigger the `DATASOURCE` stack directly with variable overrides:

```bash
seristack trigger \
  -c ./opsyyamls/oci_bucket.yaml \
  --stack DATASOURCE \
  --var namespace=bm0fmmqpaonp \
  --var name=seristack \
  --var region=ap-mumbai-1 \
  --var config_path=/home/sudharsane/.oci/config
```

### 2. HTTP API

Serve the stack over HTTP (keep bound to `127.0.0.1` behind a TLS/auth reverse proxy in production):

```bash
seristack run -c ./opsyyamls/oci_bucket.yaml
```

### 3. MCP (AI Agents & IDEs)

Expose the stack as an MCP tool (using its `description` metadata):

```bash
seristack mcp -c ./opsyyamls/oci_bucket.yaml -t streamableHTTP
```

*(Also supports `stdio` and `SSE` transports per SeriStack docs.)*

### 4. Terraform (Opsy)

```hcl
terraform {
  required_providers {
    opsy = {
      source = "TechXploreLabs/opsy"
    }
  }
}

provider "opsy" {
  local {
    folder_path = "${path.module}/opsyyamls"
  }
}

data "opsy_seristack" "bucket" {
  type = "oci_bucket"
  vars = {
    namespace = "bm0fmmqpaonp"
    name      = "seristack"
    region    = "ap-mumbai-1"
  }
}

output "bucket_data" {
  value = data.opsy_seristack.bucket.output
}
```

```bash
terraform init
terraform apply
```

### 5. Ansible

```yaml
---
- name: SeriStack Ansible integration
  hosts: localhost
  gather_facts: false

  tasks:
    - name: oci bucket datasource
      techxplorelabs.seristack.run:
        config: ./opsyyamls/oci_bucket.yaml
        stackname: DATASOURCE
        vars:
          name: seristack
          namespace: bm0fmmqpaonp
          region: ap-mumbai-1
          config_path: "/home/sudharsane/.oci/config"
      register: todo

    - name: Show complete API response
      ansible.builtin.debug:
        msg: "{{ todo.output | from_json }}"
```

```bash
ansible-playbook playbook.yml
```

## Security Notes

- Commands run with the privileges of the invoking user/process (not a sandbox).
- Enforce `allowed_value` and anchored `allowed_regex` rules on all variables substituted into shell commands.
- For HTTP deployments, keep SeriStack on `127.0.0.1` behind a reverse proxy (e.g., nginx or Caddy) that handles TLS, authentication, and per-stack identity headers, and mark secrets with `sensitive: true` so they stay out of JSON audit logs.