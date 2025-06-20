package request

import (
	"crypto/tls"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"sync"
	"time"

	"golang.org/x/net/http/httpproxy"
)

type HTTPClientConfig struct {
	// if timeout is nil, use default 10s
	Timeout time.Duration

	// if proxy is empty, use default system proxy
	// if proxy is "direct", use direct connection
	// if proxy string parse failed, use default system proxy
	Proxy string

	// follow 302 redirect
	FollowDirect bool

	// bind outgoing request network interface
	InterfaceName string
}

var (
	DefaultHTTPClient *http.Client = NewHTTPClient(&HTTPClientConfig{
		Timeout:       10 * time.Second,
		Proxy:         "",
		FollowDirect:  true,
		InterfaceName: "",
	})

	InitDefaultHTTPClientOnce sync.Once
)

var DefaultUserAgent = "Mozilla/5.0 (Linux; Android 10; Pixel 3) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/88.0.4324.181 Mobile Safari/537.36"

func NewHTTPClient(config *HTTPClientConfig) *http.Client {

	timeout := 10 * time.Second
	if config.Timeout != 0 {
		timeout = config.Timeout
	}

	// Determine proxy settings
	var proxyFunc func(req *http.Request) (*url.URL, error)

	// log.Printf("config.Proxy: %s", config.Proxy)

	switch config.Proxy {
	case "":
		proxyFunc = http.ProxyFromEnvironment
		systemProxyConfig := httpproxy.FromEnvironment()
		log.Printf("HTTP Client use default system proxy: %v", systemProxyConfig)

	case "direct":
		proxyFunc = nil
		log.Printf("HTTP Client use direct connection")

	default:
		proxyURL, err := url.Parse(config.Proxy)
		if err != nil {
			proxyFunc = http.ProxyFromEnvironment
			log.Printf("parse proxy URL failed: %s, use default system proxy", err)
		}
		proxyFunc = http.ProxyURL(proxyURL)
		log.Printf("HTTP Client use proxy server: %s", proxyURL)
	}

	// checkRedirect is used to handle 302 redirect
	// if FollowDirect is true, it will return http.ErrUseLastResponse and return the follow response.
	var checkRedirect func(req *http.Request, via []*http.Request) error
	if !config.FollowDirect {
		checkRedirect = func(req *http.Request, via []*http.Request) error {
			if len(via) >= 10 {
				return http.ErrUseLastResponse // prevent redirect loop
			}
			return http.ErrUseLastResponse // return the last response
		}
		log.Printf("HTTP Client will not follow 302 redirect")
	}

	// http client network interface binding
	var localAddr net.Addr

	if config.InterfaceName != "" {
		// returns the interface specified by the name

		iface, err := net.InterfaceByName(config.InterfaceName)
		if err != nil {
			log.Printf("Error getting interface %s: %v", config.InterfaceName, err)
		}

		if iface != nil {
			// Get the ip address with the interface
			addrs, err := iface.Addrs()
			if err != nil || len(addrs) == 0 {
				log.Printf("Error getting addresses for interface %s: %v", config.InterfaceName, err)
			} else {
				// use the first address as the local address
				localAddr = addrs[0]
				log.Printf("HTTP Client will bind to interface %s with address %s", config.InterfaceName, localAddr.String())
			}

		}
	}

	// create a dial context function that binds to the specified interface

	dialer := &net.Dialer{
		Timeout:   timeout,
		KeepAlive: 3 * timeout,
		LocalAddr: localAddr,
	}

	var HTTPClient = &http.Client{
		Timeout: timeout,

		// handle direct
		CheckRedirect: checkRedirect,

		// transport config
		Transport: &http.Transport{
			Proxy:               proxyFunc,
			MaxIdleConns:        20000,
			MaxIdleConnsPerHost: 10000,

			// TLS config
			TLSClientConfig: &tls.Config{
				InsecureSkipVerify: true,
			},
			TLSHandshakeTimeout: timeout,

			DialContext: dialer.DialContext,

			// IdleConnTimeout: 2 * timeout,

			// ExpectContinueTimeout: 1 * time.Second,

			DisableKeepAlives: false,
		},
	}

	return HTTPClient

}

func InitDefaultHTTPClient(cfg *HTTPClientConfig) *http.Client {
	InitDefaultHTTPClientOnce.Do(func() {
		DefaultHTTPClient = NewHTTPClient(cfg)
	})

	return DefaultHTTPClient
}

func NewHTTPRequest(method, url string, body io.Reader, useragent ...string) (*http.Request, error) {

	request, err := http.NewRequest(method, url, body)
	if err != nil {
		return nil, err
	}

	// set headers
	if len(useragent) > 0 {
		request.Header.Set("User-Agent", useragent[0])
	} else {
		request.Header.Set("User-Agent", DefaultUserAgent)
	}

	request.Header.Set("Accept", "*/*")
	request.Header.Set("Accept-Language", "en-US,en;q=0.5")
	// if set Accept-Encoding, the response body will not be decompressed gzip automatically.
	// ref: https://stackoverflow.com/a/38954490/22573614
	// request.Header.Set("Accept-Encoding", "gzip, deflate, br")
	request.Header.Set("Connection", "keep-alive")
	request.Header.Set("Upgrade-Insecure-Requests", "1")
	request.Header.Set("Cache-Control", "max-age=0")

	return request, nil
}

func GetRequest(client *http.Client, url string) ([]byte, error) {
	request, err := NewHTTPRequest("GET", url, nil)
	if err != nil {
		return nil, err
	}

	response, err := client.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()

	body, err := io.ReadAll(response.Body)
	if err != nil {
		return nil, err
	}

	return body, nil
}
