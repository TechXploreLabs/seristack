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
