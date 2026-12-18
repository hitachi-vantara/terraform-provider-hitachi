terraform {
  required_providers {
    hitachi = {
      version = "2.5.0"
      source  = "localhost/hitachi-vantara/hitachi"
    }
  }
}

provider "hitachi" {
  san_storage_system {
    serial        = var.serial_number
    management_ip = "10.10.11.12"
    username      = var.hitachi_storage_user
    password      = var.hitachi_storage_password
  }

}
