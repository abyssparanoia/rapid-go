#!/bin/bash

# E2E Tests: CLI task command `task create-root-admin`
# Uses its own email so it does not interfere with the admin created in admin_setup.sh.

test_cli_create_root_admin() {
    print_step "CLI - task create-root-admin"

    local cli_email="e2e-cli-admin-${TEST_ID}@example.com"
    local cli_display_name="E2E CLI Admin ${TEST_ID}"
    local output exit_code

    # 1. The command exits 0 and prints the created credentials
    print_info "Creating root admin with email: $cli_email"
    output=$("$CLI_PATH" task create-root-admin --email "$cli_email" --display-name "$cli_display_name" 2>&1) && exit_code=0 || exit_code=$?

    if [ "$exit_code" -eq 0 ]; then
        print_success "create-root-admin exited with 0"
    else
        print_error "create-root-admin exited with $exit_code"
        echo "$output"
        exit 1
    fi

    local cli_admin_id cli_auth_uid cli_password
    cli_admin_id=$(echo "$output" | grep "AdminID:" | awk '{print $2}')
    cli_auth_uid=$(echo "$output" | grep "AuthUID:" | awk '{print $2}')
    cli_password=$(echo "$output" | grep "Password:" | awk '{print $2}')

    if [ -n "$cli_admin_id" ] && [ -n "$cli_auth_uid" ] && [ -n "$cli_password" ]; then
        print_success "Output contains AdminID, AuthUID and Password"
        print_info "  AdminID: $cli_admin_id"
        print_info "  AuthUID: $cli_auth_uid"
    else
        print_error "Output is missing AdminID, AuthUID or Password"
        echo "$output"
        exit 1
    fi

    # 2. The printed credentials sign in through the debug endpoint
    # @e2e POST /debug/v1/admins/-/id_token
    local response cli_token
    response=$(curl -s -X POST "$BASE_URL/debug/v1/admins/-/id_token" \
        -H "Content-Type: application/json" \
        -d "{\"email\":\"$cli_email\",\"password\":\"$cli_password\"}")

    cli_token=$(echo "$response" | jq -r '.id_token // empty')

    if [ -n "$cli_token" ]; then
        print_success "Printed credentials return an ID token"
    else
        print_error "Failed to get an ID token with the printed credentials"
        echo "$response"
        exit 1
    fi

    # 3. Running the command again with the same email fails
    output=$("$CLI_PATH" task create-root-admin --email "$cli_email" --display-name "$cli_display_name" 2>&1) && exit_code=0 || exit_code=$?

    if [ "$exit_code" -ne 0 ]; then
        print_success "Second create-root-admin with the same email exited with $exit_code"
    else
        print_error "Second create-root-admin with the same email exited with 0"
        echo "$output"
        exit 1
    fi

    echo ""
}
