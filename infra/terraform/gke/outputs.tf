output "cluster_name" {
  value = google_container_cluster.this.name
}

output "location" {
  value = google_container_cluster.this.location
}

output "node_image_type" {
  description = "Node image requested. The kernel each node got is read after apply into node-kernel.txt."
  value       = google_container_node_pool.x86.node_config[0].image_type
}

output "node_version" {
  description = "Kubelet version of the node pool."
  value       = google_container_node_pool.x86.version
}

output "kubeconfig" {
  description = "Kubeconfig that authenticates with gke-gcloud-auth-plugin (install it with gcloud components)."
  sensitive   = true
  value = yamlencode({
    apiVersion      = "v1"
    kind            = "Config"
    current-context = var.cluster_name
    clusters = [{
      name = var.cluster_name
      cluster = {
        server                     = "https://${google_container_cluster.this.endpoint}"
        certificate-authority-data = google_container_cluster.this.master_auth[0].cluster_ca_certificate
      }
    }]
    contexts = [{
      name    = var.cluster_name
      context = { cluster = var.cluster_name, user = var.cluster_name }
    }]
    users = [{
      name = var.cluster_name
      user = {
        exec = {
          apiVersion         = "client.authentication.k8s.io/v1beta1"
          command            = "gke-gcloud-auth-plugin"
          provideClusterInfo = true
          interactiveMode    = "Never"
        }
      }
    }]
  })
}
