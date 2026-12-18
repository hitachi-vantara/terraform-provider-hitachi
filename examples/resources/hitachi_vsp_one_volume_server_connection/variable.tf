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

variable "vsp_address" {
  type        = string
  description = "Management IP address of the storage system."
}

variable "serial_number" {
  type        = number
  description = "Serial number of the storage system."
}
