variable "project_id" {
  description = "GCP project that owns the cluster."
  type        = string
}

variable "region" {
  description = "Region for the VPC and the cluster. Say it in chat before any apply."
  type        = string
  default     = "us-central1"
}

variable "zone" {
  description = "Single zone for a zonal cluster (cheaper than regional: one control plane zone, nodes in one zone)."
  type        = string
  default     = "us-central1-a"
}

variable "cluster_name" {
  description = "Cluster name; also the prefix for the VPC and subnet."
  type        = string
  default     = "lantern"
}

variable "kubernetes_version" {
  description = "Minimum control plane version. null lets the release channel pick its default."
  type        = string
  default     = null
}

variable "release_channel" {
  description = "GKE release channel. RAPID gets the newest kubelet PSI support first."
  type        = string
  default     = "RAPID"
}

variable "machine_type" {
  description = "x86_64 machine type for the one node pool."
  type        = string
  default     = "e2-standard-4"
}

variable "node_count" {
  description = "Nodes in the pool. Say it in chat before any apply."
  type        = number
  default     = 2

  validation {
    condition     = var.node_count >= 1 && var.node_count <= 4
    error_message = "Keep the pool small: 1 to 4 nodes."
  }
}

variable "disk_size_gb" {
  description = "Boot disk per node."
  type        = number
  default     = 50
}

variable "image_type" {
  description = "Node image. COS_CONTAINERD is Container-Optimized OS; its kernel version goes to node-kernel.txt."
  type        = string
  default     = "COS_CONTAINERD"
}

variable "datapath_provider" {
  description = "LEGACY_DATAPATH keeps kube-proxy and iptables conntrack (the conntrack fault needs it). ADVANCED_DATAPATH is Dataplane V2 (Cilium eBPF)."
  type        = string
  default     = "LEGACY_DATAPATH"
}

variable "expires_on" {
  description = "Date (YYYY-MM-DD) after which anything still running is a leak. Put on every resource as a label."
  type        = string

  validation {
    condition     = can(regex("^[0-9]{4}-[0-9]{2}-[0-9]{2}$", var.expires_on))
    error_message = "expires_on must look like 2026-12-21."
  }
}

variable "owner" {
  description = "Label value naming who created the cluster (lowercase, digits, - and _ only)."
  type        = string
  default     = "lantern"
}
