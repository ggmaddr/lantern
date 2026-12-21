variable "region" {
  description = "AWS region. Say it in chat before any apply."
  type        = string
  default     = "us-east-1"
}

variable "cluster_name" {
  description = "EKS cluster name; also the prefix for the VPC."
  type        = string
  default     = "lantern"
}

variable "kubernetes_version" {
  description = "EKS Kubernetes version. Pick one that `aws eks describe-cluster-versions` lists as standard support on the day."
  type        = string
}

variable "instance_type" {
  description = "x86_64 instance type for the one managed node group."
  type        = string
  default     = "m6i.xlarge"
}

variable "node_count" {
  description = "Nodes in the group (min = max = desired). Say it in chat before any apply."
  type        = number
  default     = 2

  validation {
    condition     = var.node_count >= 1 && var.node_count <= 4
    error_message = "Keep the group small: 1 to 4 nodes."
  }
}

variable "disk_size_gb" {
  description = "Root volume per node."
  type        = number
  default     = 50
}

variable "ami_type" {
  description = "Node AMI. AL2023 uses cgroup v2; its kernel version goes to node-kernel.txt."
  type        = string
  default     = "AL2023_x86_64_STANDARD"
}

variable "expires_on" {
  description = "Date (YYYY-MM-DD) after which anything still running is a leak. Put on every resource as a tag."
  type        = string

  validation {
    condition     = can(regex("^[0-9]{4}-[0-9]{2}-[0-9]{2}$", var.expires_on))
    error_message = "expires_on must look like 2026-12-21."
  }
}

variable "owner" {
  description = "Tag value naming who created the cluster."
  type        = string
  default     = "lantern"
}
