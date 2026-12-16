package main

import (
	"context"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readpref"
	"go.mongodb.org/mongo-driver/v2/mongo/writeconcern"
	"net/url"
	"strings"
	"time"
)

func mongoState(expected string, writable, readOnly, secondary bool) string {
	if !writable && !secondary && !readOnly {
		return "mongodb state unavailable"
	}
	return expectedState("mongodb", expected, readOnly || !writable)
}
func mongoProbe(ctx context.Context, t Target) string {
	u, e := url.Parse(t.Address)
	if e != nil || (u.Scheme != "mongodb" && u.Scheme != "mongodb+srv") {
		return "mongodb config"
	}
	database := strings.TrimPrefix(u.Path, "/")
	if database == "" || strings.Contains(database, "/") {
		return "mongodb database required"
	}
	pref := readpref.Nearest()
	if t.Mode == "readwrite" {
		pref = readpref.Primary()
	}
	c, e := mongo.Connect(options.Client().ApplyURI(t.Address).SetReadPreference(pref).SetWriteConcern(writeconcern.Majority()).SetRetryWrites(false))
	if e != nil {
		return "mongodb config"
	}
	defer func() {
		cc, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		c.Disconnect(cc)
	}()
	d := c.Database(database)
	if c.Ping(ctx, pref) != nil {
		return "mongodb connect"
	}
	if t.Expected != "" || t.Mode == "readwrite" {
		var h struct {
			Writable  bool `bson:"isWritablePrimary"`
			ReadOnly  bool `bson:"readOnly"`
			Secondary bool `bson:"secondary"`
		}
		if d.RunCommand(ctx, bson.D{{Key: "hello", Value: 1}}, options.RunCmd().SetReadPreference(pref)).Decode(&h) != nil {
			return "mongodb state check"
		}
		if stage := mongoState(t.Expected, h.Writable, h.ReadOnly, h.Secondary); stage != "" {
			return stage
		}
		if t.Mode == "readwrite" && (h.ReadOnly || !h.Writable) {
			return "mongodb readonly"
		}
	}
	coll := d.Collection("probepilot_probe_check")
	id := bson.NewObjectID()
	if t.Mode != "readwrite" {
		var v bson.M
		e = coll.FindOne(ctx, bson.M{"_id": id}).Decode(&v)
		if e != nil && e != mongo.ErrNoDocuments {
			return "mongodb read"
		}
		return "ok"
	}
	if _, e = coll.InsertOne(ctx, bson.M{"_id": id, "value": id.Hex(), "created": time.Now()}); e != nil {
		return "mongodb write"
	}
	cleanup := func() bool {
		cc, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		res, e := coll.DeleteOne(cc, bson.M{"_id": id})
		return e == nil && res.DeletedCount == 1
	}
	var v struct{ Value string }
	if coll.FindOne(ctx, bson.M{"_id": id}).Decode(&v) != nil || v.Value != id.Hex() {
		if !cleanup() {
			return "mongodb cleanup"
		}
		return "mongodb read"
	}
	if !cleanup() {
		return "mongodb cleanup"
	}
	return "ok"
}
