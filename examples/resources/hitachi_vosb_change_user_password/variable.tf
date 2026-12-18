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

variable "current_password" {
  type        = string
  description = "Current password of the storage user."
  sensitive   = true
}

variable "new_password" {
  type        = string
  description = "New password of the storage user."
  sensitive   = true
}
