package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

const version = "0.0.1"

type TlsConfig struct {
	InsecureSkipVerify bool `yaml:"insecure_skip_verify"`
}

type HttpConfig struct {
	TlsConfig TlsConfig `yaml:"tls_config"`
}

type EmailConfig struct {
	SendResolved bool   `yaml:"send_resolved"`
	From         string `yaml:"from,omitempty"`
	To           string `yaml:"to"`
}

type WebhookConfig struct {
	Url          string     `yaml:"url"`
	SendResolved bool       `yaml:"send_resolved"`
	HttpConfig   HttpConfig `yaml:"http_config"`
}

type Receiver struct {
	Name           string          `yaml:"name"`
	EmailConfigs   []EmailConfig   `yaml:"email_configs,omitempty"`
	WebhookConfigs []WebhookConfig `yaml:"webhook_configs,omitempty"`
}

type Receivers struct {
	Receivers []Receiver `yaml:"receivers"`
}

type Route struct {
	Matchers []string `yaml:"matchers"`
	Receiver string   `yaml:"receiver"`
	Continue bool     `yaml:"continue,omitempty"`
}

type Routes struct {
	Routes []Route `yaml:"routes"`
}

type RootRoute struct {
	GroupBy        []string `yaml:"group_by"`
	GroupWait      string   `yaml:"group_wait,omitempty"`
	GroupInterval  string   `yaml:"group_interval,omitempty"`
	RepeatInterval string   `yaml:"repeat_interval,omitempty"`
	Receiver       string   `yaml:"receiver"`
	Routes         []Route  `yaml:"routes"`
}

type Service struct {
	Owner              string `yaml:"owner"`
	ContactEmail       string `yaml:"contact_email,omitempty"`
	ContactChat        string `yaml:"contact_chat,omitempty"`
	AlertEmail         string `yaml:"alert_email,omitempty"`
	WebhookUrl         string `yaml:"webhook_url,omitempty"`
	InsecureSkipVerify bool   `yaml:"insecure_skip_verify,omitempty"`
}

type Services struct {
	Services map[string]Service `yaml:"services"`
}

func main() {
	showVersion := false
	servicesFile := "./services.yaml"
	routesDirectory := "./routes"
	alertReceiversFile := "./am_receivers.yaml"
	alertRoutesFile := "./am_routes.yaml"
	orphanAlertEmail := "unassigned-alerts@example.com"

	var services Services
	var receivers Receivers
	var routes Routes

	flag.BoolVar(&showVersion, "version", showVersion, "Print the version and exit")
	flag.StringVar(&servicesFile, "service-data", servicesFile, "Service Data")
	flag.StringVar(&routesDirectory, "routes-directory", routesDirectory, "AM Routing configuration directory")
	flag.StringVar(&alertRoutesFile, "alert-routing-file", alertRoutesFile, "Alert Routes Configuration File")
	flag.StringVar(&alertReceiversFile, "alert-receivers-file", alertReceiversFile, "Alert Receivers Configuration File")
	flag.StringVar(&orphanAlertEmail, "orphanAlertEmail", orphanAlertEmail, "Unowned Alert Receiver Email Address")
	flag.Parse()

	if showVersion {
		fmt.Printf("Version: %s\n", version)
		return
	}

	services.getConf(servicesFile)
	receivers.generateReceivers(orphanAlertEmail, services)
	routes.generateRoutes(services)

	if err := writeYAMLfile(routesDirectory, alertReceiversFile, receivers); err != nil {
		log.Fatal(err)
	}
	if err := writeYAMLfile(routesDirectory, alertRoutesFile, buildAMRoutes(routes)); err != nil {
		log.Fatal(err)
	}
}

func getUrl(c string) string {
	//TODO
	return c
}

func (r *Receivers) generateReceivers(orphanAlertEmail string, services Services) *Receivers {
	for service, serviceData := range services.Services {
		if len(serviceData.AlertEmail) > 0 {
			r.Receivers = append(r.Receivers, Receiver{
				Name: "email:" + service,
				EmailConfigs: []EmailConfig{{
					SendResolved: true,
					To:           serviceData.AlertEmail,
				}},
			})
		}
		if len(serviceData.WebhookUrl) > 0 {
			r.Receivers = append(r.Receivers, Receiver{
				Name: "webhook:" + service,
				WebhookConfigs: []WebhookConfig{{
					Url:          getUrl(serviceData.WebhookUrl),
					SendResolved: true,
					HttpConfig: HttpConfig{
						TlsConfig: TlsConfig{InsecureSkipVerify: serviceData.InsecureSkipVerify},
					},
				}},
			})
		}
	}

	r.Receivers = append(r.Receivers, Receiver{
		Name: "email:default-receiver",
		EmailConfigs: []EmailConfig{{
			SendResolved: true,
			To:           orphanAlertEmail,
		}},
	})
	return r
}

func (r *Routes) generateRoutes(services Services) *Routes {
	for service, serviceData := range services.Services {
		matcher := []string{"service=\"" + service + "\""}
		if len(serviceData.AlertEmail) > 0 {
			r.Routes = append(r.Routes, Route{
				Matchers: matcher,
				Receiver: "email:" + service,
				Continue: len(serviceData.WebhookUrl) > 0,
			})
		}
		if len(serviceData.WebhookUrl) > 0 {
			r.Routes = append(r.Routes, Route{
				Matchers: matcher,
				Receiver: "webhook:" + service,
			})
		}
	}
	return r
}

func buildAMRoutes(routes Routes) map[string]RootRoute {
	return map[string]RootRoute{
		"route": {
			GroupBy:        []string{"alertname"},
			GroupWait:      "30s",
			GroupInterval:  "5m",
			RepeatInterval: "1h",
			Receiver:       "email:default-receiver",
			Routes:         routes.Routes,
		},
	}
}

func (s *Services) getConf(servicesFile string) *Services {
	yamlFile, err := os.ReadFile(servicesFile)
	if err != nil {
		log.Fatalf("read %s: %v", servicesFile, err)
	}
	if err := yaml.Unmarshal(yamlFile, s); err != nil {
		log.Fatalf("unmarshal: %v", err)
	}
	return s
}

func writeYAMLfile(outputDir string, filename string, v interface{}) error {
	if err := os.MkdirAll(outputDir, 0777); err != nil {
		return err
	}
	data, err := yaml.Marshal(v)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(outputDir, filename), data, 0666)
}
