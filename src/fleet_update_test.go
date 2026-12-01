package main

import (
 "encoding/json"
 "strings"
 "testing"
 "time"
)

func previewFleetMessage(version string, approved bool)[]byte{
 msg:=map[string]any{
  "request_id":"fleet-test-20261201",
  "channel":"preview",
  "target_version":version,
  "execute":approved,
  "expires_at":time.Now().Add(time.Hour).UTC().Format(time.RFC3339Nano),
 }
 b,_:=json.Marshal(msg)
 return b
}
func TestFleetPushValidatesApprovalChannelVersionAndTTL(t *testing.T){
 cmd,e:=parseFleetCommand(previewFleetMessage("2.0.1-test.15",true))
 if e!=nil||cmd.Channel!="preview"||cmd.Version!="2.0.1-test.15"{t.Fatalf("valid command rejected: %+v %v",cmd,e)}
 if _,e=parseFleetCommand(previewFleetMessage("2.0.1-test.15",false));e==nil{
  t.Fatal("unapproved remote update accepted")
 }
 if _,e=parseFleetCommand(previewFleetMessage("2.0.1",true));e==nil{
  t.Fatal("stable release accepted by Preview")
 }
 if _,e=parseFleetCommand(previewFleetMessage("2.0.1-test.15; rm -rf /",true));e==nil{
  t.Fatal("shell payload accepted as version")
 }
 payload:=strings.Replace(string(previewFleetMessage("2.0.1-test.15",true)),
  "\"preview\"","\"stable\"",1)
 if _,e=parseFleetCommand([]byte(payload));e==nil{
  t.Fatal("wrong deployment channel accepted")
 }
 payload=strings.Replace(string(previewFleetMessage("2.0.1-test.15",true)),
  "fleet-test-20261201","../../dangerous",1)
 if _,e=parseFleetCommand([]byte(payload));e==nil{
  t.Fatal("unsafe command identifier accepted")
 }
}
func TestFleetSSERequiresHTTPSAndExplicitEnrollment(t *testing.T){
 t.Setenv("CLIPCATCH_FLEET_ALLOW_LOCAL_TEST","")
 if _,e:=fleetStreamURL("http://updates.example.com/v1/events");e==nil{
  t.Fatal("Remote hub must require HTTPS")
 }
 if _,e:=fleetStreamURL("https://example.com/other");e==nil{
  t.Fatal("Unexpected endpoint accepted")
 }
 if _,e:=fleetStreamURL("https://username:password@example.com/v1/events");e==nil{
  t.Fatal("Inline credentials accepted")
 }
 url,e:=fleetStreamURL("https://updates.example.com/v1/events?evil=1")
 if e!=nil||url!="https://updates.example.com/v1/events?channel=preview"{
  t.Fatalf("Unexpected fleet URL %q %v",url,e)
 }
 t.Setenv("CLIPCATCH_FLEET_ALLOW_LOCAL_TEST","1")
 if _,e:=fleetStreamURL("http://127.0.0.1:18991/v1/events");e!=nil{
  t.Fatalf("Expected explicitly opted-in local dev hub: %v",e)
 }
}
