# minireq

Simple HTTP Client.

Requires Go 1.27 or later.

## Feature

+ HTTP/Socks5 Proxy
+ HTTP Basic Auth
+ Params
+ JSON
+ Form
+ Upload File
+ Raw Response
+ JSON Response
+ Cookies

## Example

```go
client := NewClient()
params := Params{"foo": "bar"}
res, _ := client.Get("https://postman-echo.com/get", params)
data, _ := res.RawJSON()
fmt.Println(data)
```

## Typed JSON response

```go
type GetResponse struct {
	Args map[string]string `json:"args"`
}

res, err := client.Get("https://postman-echo.com/get", Params{"foo": "bar"})
if err != nil {
	return err
}
data, err := res.RawJSONAs[GetResponse]()
```

NDJSON events can be decoded the same way:

```go
event, err := reader.ReadEvent(ctx)
if err != nil {
	return err
}
data, err := event.Decode[GetResponse]()
```

## Global headers

You can set global headers on the client:

```go
client := NewClient()
client.SetHeader("X-Request-Id", "req-123")

res, err := client.Get("https://postman-echo.com/get")
```

## test

```go
go test -bench . -benchmem -run ^$

go test -bench . -benchmem -run ^$ -race
```
