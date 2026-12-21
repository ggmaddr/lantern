// Command lantern-scheduler is kube-scheduler with the LanternPressure
// Score plugin compiled in. It follows the out-of-tree pattern of
// kubernetes-sigs/scheduler-plugins (cmd/scheduler/main.go).
package main

import (
	"os"

	"k8s.io/component-base/cli"
	_ "k8s.io/component-base/metrics/prometheus/clientgo"
	_ "k8s.io/component-base/metrics/prometheus/version"
	"k8s.io/kubernetes/cmd/kube-scheduler/app"

	"github.com/gradyta/lantern/scheduler/pkg/lanternpressure"
)

func main() {
	command := app.NewSchedulerCommand(
		app.WithPlugin(lanternpressure.Name, lanternpressure.New),
	)
	os.Exit(cli.Run(command))
}
