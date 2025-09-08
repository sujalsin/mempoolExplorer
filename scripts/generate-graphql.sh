#!/bin/bash

# Generate GraphQL code
cd cmd/api
go run github.com/99designs/gqlgen generate
cd ../..
