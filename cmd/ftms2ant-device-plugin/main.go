package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	pluginapi "k8s.io/kubelet/pkg/apis/deviceplugin/v1beta1"
)

const (
	defaultResourceName  = "ftms2ant.orangefruit.dev/ant-usb"
	defaultDeviceID      = "antusb0"
	defaultHostPath      = "/dev/serial/by-id/usb-Dynastream_Innovations_ANT_USBStick2_054-if00-port0"
	defaultContainerPath = "/dev/ftms2ant-ant"
	defaultSocketDir     = "/var/lib/kubelet/device-plugins"
	defaultSocketName    = "ftms2ant-ant-usb.sock"
)

type options struct {
	resourceName  string
	deviceID      string
	hostPath      string
	probePath     string
	containerPath string
	socketDir     string
	socketName    string
	healthEvery   time.Duration
	registerEvery time.Duration
}

type antUSBPlugin struct {
	pluginapi.UnimplementedDevicePluginServer

	logger *log.Logger
	opts   options
}

func main() {
	logger := log.New(os.Stderr, "ftms2ant-device-plugin: ", log.LstdFlags|log.Lmicroseconds)
	if err := run(logger, os.Args[1:]); err != nil {
		logger.Printf("[ERROR] fatal: %v", err)
		os.Exit(1)
	}
}

func run(logger *log.Logger, args []string) error {
	opts, err := parseOptions(args)
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	plugin := &antUSBPlugin{
		logger: logger,
		opts:   opts,
	}
	return plugin.serve(ctx)
}

func parseOptions(args []string) (options, error) {
	opts := options{}
	fs := flag.NewFlagSet("ftms2ant-device-plugin", flag.ContinueOnError)
	fs.StringVar(&opts.resourceName, "resource-name", defaultResourceName, "Kubernetes extended resource name")
	fs.StringVar(&opts.deviceID, "device-id", defaultDeviceID, "stable device ID reported to kubelet")
	fs.StringVar(&opts.hostPath, "host-path", defaultHostPath, "host device path injected into allocated containers")
	fs.StringVar(&opts.probePath, "probe-path", "", "device path visible from the plugin container; defaults to --host-path")
	fs.StringVar(&opts.containerPath, "container-path", defaultContainerPath, "device path inside allocated containers")
	fs.StringVar(&opts.socketDir, "socket-dir", defaultSocketDir, "kubelet device plugin socket directory")
	fs.StringVar(&opts.socketName, "socket-name", defaultSocketName, "device plugin socket filename")
	fs.DurationVar(&opts.healthEvery, "health-interval", 5*time.Second, "device health publish interval")
	fs.DurationVar(&opts.registerEvery, "register-interval", 30*time.Second, "periodic kubelet registration interval")
	if err := fs.Parse(args); err != nil {
		return options{}, err
	}

	if opts.probePath == "" {
		opts.probePath = opts.hostPath
	}
	if err := opts.validate(); err != nil {
		return options{}, err
	}
	return opts, nil
}

func (o options) validate() error {
	if !strings.Contains(o.resourceName, "/") || strings.HasSuffix(o.resourceName, "/") || strings.HasPrefix(o.resourceName, "/") {
		return fmt.Errorf("resource-name must be a Kubernetes extended resource name, got %q", o.resourceName)
	}
	for name, value := range map[string]string{
		"device-id":      o.deviceID,
		"host-path":      o.hostPath,
		"probe-path":     o.probePath,
		"container-path": o.containerPath,
		"socket-dir":     o.socketDir,
		"socket-name":    o.socketName,
	} {
		if strings.TrimSpace(value) == "" {
			return fmt.Errorf("%s must not be empty", name)
		}
	}
	if !filepath.IsAbs(o.hostPath) {
		return fmt.Errorf("host-path must be absolute, got %q", o.hostPath)
	}
	if !filepath.IsAbs(o.probePath) {
		return fmt.Errorf("probe-path must be absolute, got %q", o.probePath)
	}
	if !filepath.IsAbs(o.containerPath) {
		return fmt.Errorf("container-path must be absolute, got %q", o.containerPath)
	}
	if !filepath.IsAbs(o.socketDir) {
		return fmt.Errorf("socket-dir must be absolute, got %q", o.socketDir)
	}
	if strings.ContainsRune(o.socketName, os.PathSeparator) {
		return fmt.Errorf("socket-name must be a filename, got %q", o.socketName)
	}
	if o.healthEvery <= 0 {
		return errors.New("health-interval must be positive")
	}
	if o.registerEvery <= 0 {
		return errors.New("register-interval must be positive")
	}
	return nil
}

func (p *antUSBPlugin) serve(ctx context.Context) error {
	socketPath := filepath.Join(p.opts.socketDir, p.opts.socketName)
	if err := os.RemoveAll(socketPath); err != nil {
		return fmt.Errorf("remove stale socket %s: %w", socketPath, err)
	}

	listener, err := net.Listen("unix", socketPath)
	if err != nil {
		return fmt.Errorf("listen on %s: %w", socketPath, err)
	}
	defer listener.Close()

	server := grpc.NewServer()
	pluginapi.RegisterDevicePluginServer(server, p)

	serveErr := make(chan error, 1)
	go func() {
		if err := server.Serve(listener); err != nil {
			serveErr <- err
		}
		close(serveErr)
	}()
	defer server.Stop()

	if err := p.register(ctx); err != nil {
		return err
	}
	p.logger.Printf("[INFO] serving resource=%s device_id=%s host_path=%s probe_path=%s container_path=%s socket=%s",
		p.opts.resourceName, p.opts.deviceID, p.opts.hostPath, p.opts.probePath, p.opts.containerPath, socketPath)

	registerTicker := time.NewTicker(p.opts.registerEvery)
	defer registerTicker.Stop()

	for {
		select {
		case <-ctx.Done():
			return nil
		case err := <-serveErr:
			if err == nil {
				return nil
			}
			return fmt.Errorf("serve device plugin: %w", err)
		case <-registerTicker.C:
			if err := p.register(ctx); err != nil {
				p.logger.Printf("[WARN] kubelet registration failed: %v", err)
			}
		}
	}
}

func (p *antUSBPlugin) register(ctx context.Context) error {
	kubeletSocket := filepath.Join(p.opts.socketDir, pluginapi.KubeletSocket)
	dialer := func(ctx context.Context, addr string) (net.Conn, error) {
		var d net.Dialer
		return d.DialContext(ctx, "unix", addr)
	}
	conn, err := grpc.DialContext(
		ctx,
		kubeletSocket,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithContextDialer(dialer),
	)
	if err != nil {
		return fmt.Errorf("connect kubelet socket %s: %w", kubeletSocket, err)
	}
	defer conn.Close()

	client := pluginapi.NewRegistrationClient(conn)
	_, err = client.Register(ctx, &pluginapi.RegisterRequest{
		Version:      pluginapi.Version,
		Endpoint:     p.opts.socketName,
		ResourceName: p.opts.resourceName,
		Options:      &pluginapi.DevicePluginOptions{},
	})
	if err != nil {
		return fmt.Errorf("register resource %s with kubelet: %w", p.opts.resourceName, err)
	}
	p.logger.Printf("[INFO] registered resource=%s endpoint=%s", p.opts.resourceName, p.opts.socketName)
	return nil
}

func (p *antUSBPlugin) GetDevicePluginOptions(context.Context, *pluginapi.Empty) (*pluginapi.DevicePluginOptions, error) {
	return &pluginapi.DevicePluginOptions{}, nil
}

func (p *antUSBPlugin) ListAndWatch(_ *pluginapi.Empty, stream pluginapi.DevicePlugin_ListAndWatchServer) error {
	ticker := time.NewTicker(p.opts.healthEvery)
	defer ticker.Stop()

	for {
		if err := stream.Send(&pluginapi.ListAndWatchResponse{
			Devices: []*pluginapi.Device{
				{
					ID:     p.opts.deviceID,
					Health: p.health(),
				},
			},
		}); err != nil {
			return err
		}

		select {
		case <-stream.Context().Done():
			return nil
		case <-ticker.C:
		}
	}
}

func (p *antUSBPlugin) Allocate(_ context.Context, reqs *pluginapi.AllocateRequest) (*pluginapi.AllocateResponse, error) {
	response := &pluginapi.AllocateResponse{}
	for _, req := range reqs.ContainerRequests {
		containerResponse := &pluginapi.ContainerAllocateResponse{}
		for _, id := range req.DevicesIds {
			if id != p.opts.deviceID {
				return nil, fmt.Errorf("unknown device id %q", id)
			}
			if health := p.health(); health != pluginapi.Healthy {
				return nil, fmt.Errorf("device %s is %s", id, health)
			}
			containerResponse.Devices = append(containerResponse.Devices, &pluginapi.DeviceSpec{
				HostPath:      p.opts.hostPath,
				ContainerPath: p.opts.containerPath,
				Permissions:   "rw",
			})
		}
		response.ContainerResponses = append(response.ContainerResponses, containerResponse)
	}
	return response, nil
}

func (p *antUSBPlugin) GetPreferredAllocation(context.Context, *pluginapi.PreferredAllocationRequest) (*pluginapi.PreferredAllocationResponse, error) {
	return &pluginapi.PreferredAllocationResponse{}, nil
}

func (p *antUSBPlugin) PreStartContainer(context.Context, *pluginapi.PreStartContainerRequest) (*pluginapi.PreStartContainerResponse, error) {
	return &pluginapi.PreStartContainerResponse{}, nil
}

func (p *antUSBPlugin) health() string {
	info, err := os.Stat(p.opts.probePath)
	if err != nil {
		return pluginapi.Unhealthy
	}
	if info.Mode()&os.ModeDevice == 0 {
		return pluginapi.Unhealthy
	}
	return pluginapi.Healthy
}
