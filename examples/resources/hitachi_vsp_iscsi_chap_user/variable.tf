variable "hitachi_storage_user" {
  type        = string
  description = "Username of the Hitachi storage system."
  sensitive   = true
}

variable "hitachi_storage_password" {
  type        = string
  description = "Password of the Hitachi storage system."
  sensitive   = true
}

variable "chap_user_password" {
  description = "Password for the iSCSI CHAP user."
  type        = string
  sensitive   = true
}

variable "serial_number" {
  type        = number
  description = "Serial number of the storage system."
}
