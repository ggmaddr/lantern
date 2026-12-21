locals {
  labels = {
    project    = "lantern"
    owner      = var.owner
    expires-on = var.expires_on
  }
}

resource "google_compute_network" "this" {
  name                    = "${var.cluster_name}-vpc"
  auto_create_subnetworks = false
}

resource "google_compute_subnetwork" "this" {
  name          = "${var.cluster_name}-nodes"
  network       = google_compute_network.this.id
  region        = var.region
  ip_cidr_range = "10.10.0.0/20"

  secondary_ip_range {
    range_name    = "pods"
    ip_cidr_range = "10.20.0.0/16"
  }

  secondary_ip_range {
    range_name    = "services"
    ip_cidr_range = "10.30.0.0/20"
  }
}

resource "google_container_cluster" "this" {
  name     = var.cluster_name
  location = var.zone

  network    = google_compute_network.this.id
  subnetwork = google_compute_subnetwork.this.id

  min_master_version = var.kubernetes_version
  datapath_provider  = var.datapath_provider

  remove_default_node_pool = true
  initial_node_count       = 1
  deletion_protection      = false

  resource_labels = local.labels

  release_channel {
    channel = var.release_channel
  }

  ip_allocation_policy {
    cluster_secondary_range_name  = "pods"
    services_secondary_range_name = "services"
  }
}

resource "google_container_node_pool" "x86" {
  name       = "x86"
  cluster    = google_container_cluster.this.id
  location   = var.zone
  node_count = var.node_count

  management {
    auto_repair  = true
    auto_upgrade = false
  }

  node_config {
    machine_type = var.machine_type
    image_type   = var.image_type
    disk_size_gb = var.disk_size_gb
    disk_type    = "pd-balanced"

    labels          = local.labels
    resource_labels = local.labels

    oauth_scopes = ["https://www.googleapis.com/auth/cloud-platform"]

    linux_node_config {
      cgroup_mode = "CGROUP_MODE_V2"
    }

    shielded_instance_config {
      enable_secure_boot = true
    }

    workload_metadata_config {
      mode = "GKE_METADATA"
    }
  }
}
