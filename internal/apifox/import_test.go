package apifox

import (
	"strings"
	"testing"
)

const petstore = `
openapi: 3.0.0
info:
  title: PetStore
  version: 1.0.0
servers:
  - url: https://api.example.com/v1
paths:
  /pets:
    get:
      tags: [Pets]
      summary: List pets
      parameters:
        - name: limit
          in: query
          required: true
          schema:
            type: integer
    post:
      tags: [Pets]
      summary: Create pet
      requestBody:
        content:
          application/json:
            schema:
              $ref: '#/components/schemas/Pet'
  /pets/{id}:
    delete:
      tags: [Pets]
      summary: Delete pet
components:
  schemas:
    Pet:
      type: object
      properties:
        id:
          type: integer
        name:
          type: string
        tags:
          type: array
          items:
            type: string
`

func TestImportOpenAPI(t *testing.T) {
	folders, err := ImportOpenAPI(petstore)
	if err != nil {
		t.Fatal(err)
	}
	if len(folders) != 1 {
		t.Fatalf("expect 1 tag folder, got %d", len(folders))
	}
	f := folders[0]
	if f.Name != "Pets" {
		t.Errorf("folder name = %q, want Pets", f.Name)
	}
	if len(f.Requests) != 3 {
		t.Fatalf("expect 3 requests, got %d", len(f.Requests))
	}
	byName := map[string]Request{}
	for _, r := range f.Requests {
		byName[r.Name] = r
	}
	// GET with required query param + base url
	get := byName["List pets"]
	if get.Method != "GET" {
		t.Errorf("List pets method = %q", get.Method)
	}
	if !strings.HasPrefix(get.URL, "https://api.example.com/v1/pets") {
		t.Errorf("List pets url = %q", get.URL)
	}
	if len(get.QueryParams) != 1 || get.QueryParams[0].Key != "limit" || get.QueryParams[0].Value != "1" {
		t.Errorf("List pets query = %+v", get.QueryParams)
	}
	// POST with $ref body
	post := byName["Create pet"]
	if post.BodyType != "json" {
		t.Errorf("Create pet bodyType = %q", post.BodyType)
	}
	if !strings.Contains(post.Body, "\"name\"") || !strings.Contains(post.Body, "\"id\"") {
		t.Errorf("Create pet body missing resolved Pet fields: %s", post.Body)
	}
	// DELETE present
	if _, ok := byName["Delete pet"]; !ok {
		t.Errorf("Delete pet not imported")
	}
	t.Logf("imported %d requests; POST body:\n%s", len(f.Requests), post.Body)
}
