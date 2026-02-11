// Package fake provides test doubles for kurtosis interfaces.
//
// # Example - Reader Usage
//
//	reader := fake.NewReader("test-enclave",
//	    fake.WithServices("server-1", "server-2"),
//	)
//
//	services, _ := reader.GetServiceNames(ctx)
//
// # Example - Client Usage
//
//	client := fake.NewClient("test-enclave",
//	    fake.WithCreated(false),
//	)
//
//	_ = client.CreateEnclave(ctx)
//	_ = client.StartPackage(ctx)
//
// # Example - Error Injection
//
//	client := fake.NewClient("test-enclave",
//	    fake.WithStartPackageError(errors.New("k8s down")),
//	)
//
//	err := client.StartPackage(ctx)
package fake
