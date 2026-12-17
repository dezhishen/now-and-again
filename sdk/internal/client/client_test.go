package client

import (
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

func TestHTTPClient_ConcurrentSettersAndRequests(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"success":true,"data":[]}`))
	}))
	defer ts.Close()

	c := NewHTTPClient(ts.URL, "initial")
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			for j := 0; j < 50; j++ {
				c.SetToken("tok")
				c.SetFamilyID("fam")
				c.SetTimezone("Asia/Shanghai")
				c.SetBaseURL(ts.URL)
			}
		}(i)
	}
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 30; j++ {
				if err := c.Do("GET", "/api/tasks", nil, nil); err != nil {
					t.Errorf("Do: %v", err)
					return
				}
			}
		}()
	}
	wg.Wait()
}
