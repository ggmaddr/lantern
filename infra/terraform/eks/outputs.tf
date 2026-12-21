output "cluster_name" {
  value = module.eks.cluster_name
}

output "region" {
  value = var.region
}

output "node_ami_type" {
  description = "Node AMI type requested. The kernel each node got is read after apply into node-kernel.txt."
  value       = var.ami_type
}

output "kubeconfig" {
  description = "Kubeconfig that authenticates with `aws eks get-token`."
  sensitive   = true
  value = yamlencode({
    apiVersion      = "v1"
    kind            = "Config"
    current-context = var.cluster_name
    clusters = [{
      name = var.cluster_name
      cluster = {
        server                     = module.eks.cluster_endpoint
        certificate-authority-data = module.eks.cluster_certificate_authority_data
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
          apiVersion      = "client.authentication.k8s.io/v1beta1"
          command         = "aws"
          args            = ["eks", "get-token", "--cluster-name", var.cluster_name, "--region", var.region]
          interactiveMode = "Never"
        }
      }
    }]
  })
}
