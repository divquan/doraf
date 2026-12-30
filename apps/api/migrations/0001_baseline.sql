-- The schema that the 33 Prisma migrations produced, with two intended changes:
--   * outbox_state has no QUEUED value. It existed only for Cloud Tasks.
--   * withdrawal.destination_mask holds a full account name and masked phone.
-- scripts/check-schema.sh proves that nothing else differs.

CREATE EXTENSION IF NOT EXISTS btree_gist;

CREATE EXTENSION IF NOT EXISTS pgcrypto;

CREATE TYPE agent_status AS ENUM (
    'ACTIVE',
    'SUSPENDED'
);

CREATE TYPE delivery_attempt_state AS ENUM (
    'PENDING',
    'SUBMITTED',
    'FAILED',
    'UNKNOWN'
);

CREATE TYPE delivery_channel AS ENUM (
    'SMS',
    'EMAIL'
);

CREATE TYPE delivery_message_state AS ENUM (
    'PENDING',
    'SUBMITTED',
    'DELIVERED',
    'FAILED',
    'UNKNOWN'
);

CREATE TYPE internal_auth_ceremony_type AS ENUM (
    'PASSKEY_REGISTRATION',
    'PASSKEY_AUTHENTICATION'
);

CREATE TYPE internal_credential_type AS ENUM (
    'PASSKEY'
);

CREATE TYPE internal_role AS ENUM (
    'SUPPORT',
    'ADMINISTRATOR'
);

CREATE TYPE internal_user_status AS ENUM (
    'ACTIVE',
    'SUSPENDED'
);

CREATE TYPE inventory_reservation_state AS ENUM (
    'ACTIVE',
    'CONSUMED',
    'RELEASED'
);

CREATE TYPE ledger_entry_type AS ENUM (
    'SALE_CREDIT',
    'SALE_REVERSAL_DEBIT',
    'PAYOUT_DEBIT',
    'PAYOUT_FEE_DEBIT',
    'ADJUSTMENT_CREDIT',
    'ADJUSTMENT_DEBIT',
    'PAYOUT_COMPENSATION_CREDIT'
);

CREATE TYPE order_channel_type AS ENUM (
    'WEB'
);

CREATE TYPE order_fulfillment_state AS ENUM (
    'PENDING',
    'COMPLETE',
    'EXCEPTION',
    'REFUNDED',
    'PARTIALLY_REPLACED'
);

CREATE TYPE order_item_fulfillment_state AS ENUM (
    'PENDING',
    'COMPLETE',
    'EXCEPTION',
    'REFUNDED'
);

CREATE TYPE order_payment_state AS ENUM (
    'UNPAID',
    'PAID',
    'PARTIALLY_REFUNDED',
    'FULLY_REFUNDED'
);

CREATE TYPE otp_purpose AS ENUM (
    'AGENT_REGISTRATION',
    'AGENT_SIGN_IN',
    'AGENT_WITHDRAWAL'
);

CREATE TYPE outbox_state AS ENUM (
    'PENDING',
    'CLAIMED',
    'DISPATCHED',
    'FAILED'
);

CREATE TYPE payment_attempt_classification AS ENUM (
    'PENDING',
    'ACCEPTED',
    'EXCESS'
);

CREATE TYPE payment_attempt_state AS ENUM (
    'CREATED',
    'PENDING_AUTHORIZATION',
    'VERIFYING',
    'RECONCILING',
    'SUCCESS',
    'FAILED',
    'ABANDONED'
);

CREATE TYPE payment_event_processing_state AS ENUM (
    'RECEIVED',
    'PROCESSED',
    'IGNORED',
    'INVESTIGATION'
);

CREATE TYPE product_status AS ENUM (
    'ACTIVE',
    'UNAVAILABLE'
);

CREATE TYPE refund_state AS ENUM (
    'REQUESTED',
    'SUBMITTED',
    'PENDING',
    'SUCCESS',
    'FAILED',
    'CANCELLED',
    'APPROVED',
    'SUBMITTING'
);

CREATE TYPE voucher_allocation_type AS ENUM (
    'ORIGINAL',
    'REPLACEMENT'
);

CREATE TYPE voucher_availability AS ENUM (
    'AVAILABLE',
    'RESERVED',
    'SOLD',
    'QUARANTINED',
    'VOID'
);

CREATE TYPE voucher_dispute_disposition AS ENUM (
    'NONE',
    'REPLACED',
    'REFUNDED'
);

CREATE TYPE wallet_hold_state AS ENUM (
    'ACTIVE',
    'CONSUMED',
    'RELEASED'
);

CREATE TYPE withdrawal_payout_method AS ENUM (
    'PAYSTACK',
    'MANUAL'
);

CREATE TYPE withdrawal_state AS ENUM (
    'REQUESTED',
    'APPROVED',
    'REJECTED',
    'CANCELLED',
    'AWAITING_MERCHANT_OTP',
    'SUBMITTED',
    'PENDING',
    'SUCCESS',
    'FAILED',
    'REVERSED',
    'AWAITING_MANUAL_PAYMENT'
);

CREATE FUNCTION enforce_one_active_reservation_per_voucher() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    PERFORM 1 FROM "voucher" WHERE "id" = NEW."voucher_id" FOR UPDATE;
    IF EXISTS (
        SELECT 1
        FROM "inventory_reservation_item" existing_item
        JOIN "inventory_reservation" existing_reservation
          ON existing_reservation."id" = existing_item."reservation_id"
        WHERE existing_item."voucher_id" = NEW."voucher_id"
          AND existing_reservation."state" = 'ACTIVE'
    ) THEN
        RAISE EXCEPTION 'voucher already belongs to an active reservation'
          USING ERRCODE = '23505';
    END IF;
    RETURN NEW;
END;
$$;

CREATE FUNCTION protect_ledger_entry_immutability() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
  RAISE EXCEPTION 'ledger_entry rows are append-only and cannot be updated or deleted'
    USING ERRCODE = 'insufficient_privilege';
END;
$$;

CREATE FUNCTION protect_voucher_immutable_fields() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    IF NEW."batch_id" IS DISTINCT FROM OLD."batch_id"
        OR NEW."product_id" IS DISTINCT FROM OLD."product_id"
        OR NEW."serial_ciphertext" IS DISTINCT FROM OLD."serial_ciphertext"
        OR NEW."serial_nonce" IS DISTINCT FROM OLD."serial_nonce"
        OR NEW."serial_auth_tag" IS DISTINCT FROM OLD."serial_auth_tag"
        OR NEW."serial_fingerprint" IS DISTINCT FROM OLD."serial_fingerprint"
        OR NEW."serial_mask" IS DISTINCT FROM OLD."serial_mask"
        OR NEW."serial_key_version" IS DISTINCT FROM OLD."serial_key_version"
        OR NEW."pin_ciphertext" IS DISTINCT FROM OLD."pin_ciphertext"
        OR NEW."pin_nonce" IS DISTINCT FROM OLD."pin_nonce"
        OR NEW."pin_auth_tag" IS DISTINCT FROM OLD."pin_auth_tag"
        OR NEW."pin_fingerprint" IS DISTINCT FROM OLD."pin_fingerprint"
        OR NEW."pin_mask" IS DISTINCT FROM OLD."pin_mask"
        OR NEW."pin_key_version" IS DISTINCT FROM OLD."pin_key_version"
        OR NEW."crypto_version" IS DISTINCT FROM OLD."crypto_version"
    THEN
        RAISE EXCEPTION 'voucher identity and protected values are immutable'
            USING ERRCODE = 'check_violation';
    END IF;

    IF OLD."availability" = 'SOLD'
        AND NEW."availability" <> 'SOLD'
    THEN
        RAISE EXCEPTION 'sold voucher availability is terminal'
            USING ERRCODE = 'check_violation';
    END IF;

    IF OLD."availability" = 'VOID'
        AND NEW."availability" <> 'VOID'
    THEN
        RAISE EXCEPTION 'void voucher availability is terminal'
            USING ERRCODE = 'check_violation';
    END IF;

    IF OLD."dispute_disposition" <> 'NONE'
        AND NEW."dispute_disposition" <> OLD."dispute_disposition"
    THEN
        RAISE EXCEPTION 'voucher dispute disposition is terminal'
            USING ERRCODE = 'check_violation';
    END IF;

    RETURN NEW;
END;
$$;

CREATE FUNCTION protect_wallet_hold_snapshot() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
  IF NEW.wallet_account_id <> OLD.wallet_account_id
    OR NEW.withdrawal_id <> OLD.withdrawal_id
    OR NEW.amount_minor <> OLD.amount_minor
    OR NEW.currency <> OLD.currency
  THEN
    RAISE EXCEPTION 'wallet hold financial snapshots cannot be changed';
  END IF;
  RETURN NEW;
END;
$$;

CREATE FUNCTION protect_withdrawal_financial_snapshot() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
  IF NEW.agent_id <> OLD.agent_id
    OR NEW.wallet_account_id <> OLD.wallet_account_id
    OR NEW.destination_mask <> OLD.destination_mask
    OR NEW.network <> OLD.network
    OR NEW.net_amount_minor <> OLD.net_amount_minor
    OR NEW.fee_amount_minor <> OLD.fee_amount_minor
    OR NEW.hold_amount_minor <> OLD.hold_amount_minor
    OR NEW.currency <> OLD.currency
  THEN
    RAISE EXCEPTION 'withdrawal financial snapshots cannot be changed';
  END IF;
  RETURN NEW;
END;
$$;

CREATE FUNCTION reject_audit_event_mutation() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    RAISE EXCEPTION 'audit events are append-only'
        USING ERRCODE = 'insufficient_privilege';
END;
$$;

CREATE FUNCTION reject_buyer_recovery_event_mutation() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    RAISE EXCEPTION 'buyer recovery events are append-only'
        USING ERRCODE = 'insufficient_privilege';
END;
$$;

CREATE FUNCTION reject_inventory_event_mutation() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    RAISE EXCEPTION 'inventory events are append-only'
        USING ERRCODE = 'insufficient_privilege';
END;
$$;

CREATE FUNCTION validate_wallet_hold_withdrawal_snapshot() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
  IF NOT EXISTS (
    SELECT 1
    FROM "withdrawal"
    WHERE "id" = NEW."withdrawal_id"
      AND "wallet_account_id" = NEW."wallet_account_id"
      AND "hold_amount_minor" = NEW."amount_minor"
      AND "currency" = NEW."currency"
  ) THEN
    RAISE EXCEPTION 'wallet hold must match its withdrawal financial snapshot';
  END IF;
  RETURN NEW;
END;
$$;

CREATE FUNCTION validate_withdrawal_wallet_owner() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
  IF NOT EXISTS (
    SELECT 1
    FROM "wallet_account"
    WHERE "id" = NEW."wallet_account_id"
      AND "agent_id" = NEW."agent_id"
      AND "currency" = NEW."currency"
  ) THEN
    RAISE EXCEPTION 'withdrawal wallet must belong to the agent and use the same currency';
  END IF;
  RETURN NEW;
END;
$$;

CREATE TABLE agent (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    name character varying(120) NOT NULL,
    phone_ciphertext bytea NOT NULL,
    phone_fingerprint bytea NOT NULL,
    phone_mask character varying(32) NOT NULL,
    encryption_key_id character varying(100) NOT NULL,
    format_version integer DEFAULT 1 NOT NULL,
    status agent_status DEFAULT 'ACTIVE'::agent_status NOT NULL,
    version integer DEFAULT 1 NOT NULL,
    created_at timestamp(6) with time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    updated_at timestamp(6) with time zone NOT NULL,
    web_sales_id character varying(24) DEFAULT lower(encode(gen_random_bytes(12), 'hex'::text)) NOT NULL,
    announcement character varying(200),
    banner_url character varying(255),
    logo_url character varying(255),
    slug character varying(30),
    store_name character varying(60),
    tagline character varying(120),
    theme_preset character varying(30) DEFAULT 'default'::character varying,
    whatsapp_number character varying(20),
    CONSTRAINT agent_format_version_positive CHECK ((format_version > 0)),
    CONSTRAINT agent_name_not_blank CHECK ((length(btrim((name)::text)) > 0)),
    CONSTRAINT agent_phone_ciphertext_not_empty CHECK ((octet_length(phone_ciphertext) > 0)),
    CONSTRAINT agent_phone_fingerprint_not_empty CHECK ((octet_length(phone_fingerprint) > 0)),
    CONSTRAINT agent_version_positive CHECK ((version > 0))
);

CREATE TABLE agent_onboarding (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    agent_id uuid NOT NULL,
    current_step integer DEFAULT 0 NOT NULL,
    started_at timestamp(6) with time zone,
    prices_configured_at timestamp(6) with time zone,
    products_reviewed_at timestamp(6) with time zone,
    storefront_shared_at timestamp(6) with time zone,
    completed_at timestamp(6) with time zone,
    last_dismissed_at timestamp(6) with time zone,
    created_at timestamp(6) with time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    updated_at timestamp(6) with time zone NOT NULL,
    storefront_configured_at timestamp(6) with time zone
);

CREATE TABLE agent_pricing_override (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    agent_id uuid NOT NULL,
    product_id uuid NOT NULL,
    base_price_minor bigint,
    maximum_retail_price_minor bigint,
    currency character(3) DEFAULT 'GHS'::bpchar NOT NULL,
    effective_from timestamp(6) with time zone NOT NULL,
    effective_to timestamp(6) with time zone,
    reason character varying(500) NOT NULL,
    created_at timestamp(6) with time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    updated_at timestamp(6) with time zone NOT NULL,
    CONSTRAINT agent_pricing_override_ghs CHECK ((currency = 'GHS'::bpchar)),
    CONSTRAINT agent_pricing_override_has_value CHECK (((base_price_minor IS NOT NULL) OR (maximum_retail_price_minor IS NOT NULL))),
    CONSTRAINT agent_pricing_override_local_range CHECK (((base_price_minor IS NULL) OR (maximum_retail_price_minor IS NULL) OR (maximum_retail_price_minor >= base_price_minor))),
    CONSTRAINT agent_pricing_override_nonnegative CHECK (((COALESCE(base_price_minor, (0)::bigint) >= 0) AND (COALESCE(maximum_retail_price_minor, (0)::bigint) >= 0))),
    CONSTRAINT agent_pricing_override_reason_not_blank CHECK ((length(btrim((reason)::text)) > 0)),
    CONSTRAINT agent_pricing_override_valid_window CHECK (((effective_to IS NULL) OR (effective_to > effective_from)))
);

CREATE TABLE agent_product_price (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    agent_id uuid NOT NULL,
    product_id uuid NOT NULL,
    retail_price_minor bigint NOT NULL,
    currency character(3) DEFAULT 'GHS'::bpchar NOT NULL,
    version integer DEFAULT 1 NOT NULL,
    created_at timestamp(6) with time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    updated_at timestamp(6) with time zone NOT NULL,
    CONSTRAINT agent_product_price_ghs CHECK ((currency = 'GHS'::bpchar)),
    CONSTRAINT agent_product_price_nonnegative CHECK ((retail_price_minor >= 0)),
    CONSTRAINT agent_product_price_version_positive CHECK ((version > 0))
);

CREATE TABLE agent_tenant (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    created_at timestamp(6) with time zone DEFAULT CURRENT_TIMESTAMP NOT NULL
);

CREATE TABLE audit_event (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    actor_internal_user_id uuid NOT NULL,
    actor_role internal_role NOT NULL,
    action character varying(100) NOT NULL,
    entity_type character varying(80) NOT NULL,
    entity_id character varying(160) NOT NULL,
    reason character varying(500) NOT NULL,
    authentication_strength character varying(40) NOT NULL,
    request_id character varying(100) NOT NULL,
    safe_metadata jsonb DEFAULT '{}'::jsonb NOT NULL,
    created_at timestamp(6) with time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    CONSTRAINT audit_event_action_not_blank CHECK ((length(btrim((action)::text)) > 0)),
    CONSTRAINT audit_event_authentication_strength_allowed CHECK (authentication_strength IN ('PRIMARY', 'MFA', 'PHISHING_RESISTANT')),
    CONSTRAINT audit_event_entity_id_not_blank CHECK ((length(btrim((entity_id)::text)) > 0)),
    CONSTRAINT audit_event_entity_type_not_blank CHECK ((length(btrim((entity_type)::text)) > 0)),
    CONSTRAINT audit_event_reason_not_blank CHECK ((length(btrim((reason)::text)) > 0)),
    CONSTRAINT audit_event_request_id_not_blank CHECK ((length(btrim((request_id)::text)) > 0))
);

CREATE TABLE buyer_recovery_challenge (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    order_id uuid,
    verifier_fingerprint bytea NOT NULL,
    attempt_count integer DEFAULT 0 NOT NULL,
    max_attempts integer NOT NULL,
    expires_at timestamp(6) with time zone NOT NULL,
    consumed_at timestamp(6) with time zone,
    recovery_token_fingerprint bytea,
    recovery_expires_at timestamp(6) with time zone,
    recovered_at timestamp(6) with time zone,
    created_at timestamp(6) with time zone DEFAULT CURRENT_TIMESTAMP NOT NULL
);

CREATE TABLE buyer_recovery_event (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    challenge_id uuid NOT NULL,
    order_id uuid,
    event_type character varying(80) NOT NULL,
    safe_metadata jsonb DEFAULT '{}'::jsonb NOT NULL,
    created_at timestamp(6) with time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    CONSTRAINT buyer_recovery_event_type_not_blank CHECK ((length(btrim((event_type)::text)) > 0))
);

CREATE TABLE delivery_attempt (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    delivery_message_id uuid NOT NULL,
    attempt_number integer NOT NULL,
    stable_client_reference character varying(160) NOT NULL,
    provider character varying(80) NOT NULL,
    provider_message_reference character varying(160),
    state delivery_attempt_state DEFAULT 'PENDING'::delivery_attempt_state NOT NULL,
    safe_metadata jsonb DEFAULT '{}'::jsonb NOT NULL,
    failure_classification character varying(80),
    submitted_at timestamp(6) with time zone,
    reconciled_at timestamp(6) with time zone,
    created_at timestamp(6) with time zone DEFAULT CURRENT_TIMESTAMP NOT NULL
);

CREATE TABLE delivery_message (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    order_id uuid NOT NULL,
    order_item_id uuid,
    channel delivery_channel NOT NULL,
    state delivery_message_state DEFAULT 'PENDING'::delivery_message_state NOT NULL,
    destination_ciphertext bytea NOT NULL,
    destination_mask character varying(160) NOT NULL,
    contact_encryption_key_id character varying(100) NOT NULL,
    contact_format_version integer DEFAULT 1 NOT NULL,
    stable_client_reference character varying(100) NOT NULL,
    attempt_count integer DEFAULT 0 NOT NULL,
    next_attempt_at timestamp(6) with time zone,
    created_at timestamp(6) with time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    updated_at timestamp(6) with time zone NOT NULL
);

CREATE TABLE idempotency_record (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    scope character varying(200) NOT NULL,
    key character varying(200) NOT NULL,
    operation character varying(100) NOT NULL,
    request_fingerprint bytea NOT NULL,
    outcome_reference character varying(160),
    expires_at timestamp(6) with time zone NOT NULL,
    created_at timestamp(6) with time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    CONSTRAINT idempotency_record_fingerprint_not_empty CHECK ((octet_length(request_fingerprint) > 0)),
    CONSTRAINT idempotency_record_identity_not_blank CHECK (((length(btrim((scope)::text)) > 0) AND (length(btrim((key)::text)) > 0) AND (length(btrim((operation)::text)) > 0))),
    CONSTRAINT idempotency_record_valid_expiry CHECK ((expires_at > created_at))
);

CREATE TABLE internal_auth_ceremony (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    type internal_auth_ceremony_type NOT NULL,
    internal_user_id uuid,
    enrollment_token_id uuid,
    challenge character varying(160) NOT NULL,
    credential_name character varying(80),
    attempt_count integer DEFAULT 0 NOT NULL,
    expires_at timestamp(6) with time zone NOT NULL,
    consumed_at timestamp(6) with time zone,
    created_at timestamp(6) with time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    CONSTRAINT internal_auth_ceremony_attempt_count_range CHECK (((attempt_count >= 0) AND (attempt_count <= 5))),
    CONSTRAINT internal_auth_ceremony_challenge_not_blank CHECK ((length(btrim((challenge)::text)) > 0)),
    CONSTRAINT internal_auth_ceremony_registration_shape CHECK ((((type = 'PASSKEY_REGISTRATION'::internal_auth_ceremony_type) AND (internal_user_id IS NOT NULL) AND (enrollment_token_id IS NOT NULL) AND (credential_name IS NOT NULL)) OR ((type = 'PASSKEY_AUTHENTICATION'::internal_auth_ceremony_type) AND (internal_user_id IS NULL) AND (enrollment_token_id IS NULL) AND (credential_name IS NULL)))),
    CONSTRAINT internal_auth_ceremony_valid_expiry CHECK ((expires_at > created_at))
);

CREATE TABLE internal_credential (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    internal_user_id uuid NOT NULL,
    type internal_credential_type DEFAULT 'PASSKEY'::internal_credential_type NOT NULL,
    name character varying(80) NOT NULL,
    credential_id character varying(1024) NOT NULL,
    public_key bytea NOT NULL,
    counter bigint DEFAULT 0 NOT NULL,
    transports text[] NOT NULL,
    device_type character varying(20) NOT NULL,
    backed_up boolean NOT NULL,
    aaguid character varying(36) NOT NULL,
    last_used_at timestamp(6) with time zone,
    revoked_at timestamp(6) with time zone,
    created_at timestamp(6) with time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    updated_at timestamp(6) with time zone NOT NULL,
    CONSTRAINT internal_credential_aaguid_format CHECK (((aaguid)::text ~ '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$'::text)),
    CONSTRAINT internal_credential_counter_nonnegative CHECK ((counter >= 0)),
    CONSTRAINT internal_credential_device_type_allowed CHECK (device_type IN ('singleDevice', 'multiDevice')),
    CONSTRAINT internal_credential_id_not_blank CHECK ((length(btrim((credential_id)::text)) > 0)),
    CONSTRAINT internal_credential_name_not_blank CHECK ((length(btrim((name)::text)) > 0)),
    CONSTRAINT internal_credential_public_key_not_empty CHECK ((octet_length(public_key) > 0))
);

CREATE TABLE internal_enrollment_token (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    internal_user_id uuid NOT NULL,
    created_by_internal_user_id uuid,
    token_fingerprint bytea NOT NULL,
    expires_at timestamp(6) with time zone NOT NULL,
    consumed_at timestamp(6) with time zone,
    created_at timestamp(6) with time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    CONSTRAINT internal_enrollment_token_fingerprint_length CHECK ((octet_length(token_fingerprint) = 32)),
    CONSTRAINT internal_enrollment_token_valid_expiry CHECK ((expires_at > created_at))
);

CREATE TABLE internal_user (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    display_name character varying(120) NOT NULL,
    role internal_role NOT NULL,
    status internal_user_status DEFAULT 'ACTIVE'::internal_user_status NOT NULL,
    version integer DEFAULT 1 NOT NULL,
    created_at timestamp(6) with time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    updated_at timestamp(6) with time zone NOT NULL,
    CONSTRAINT internal_user_display_name_not_blank CHECK ((length(btrim((display_name)::text)) > 0)),
    CONSTRAINT internal_user_version_positive CHECK ((version > 0))
);

CREATE TABLE inventory_batch (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    product_id uuid NOT NULL,
    vendor_name character varying(160) NOT NULL,
    vendor_reference character varying(160) NOT NULL,
    acquisition_date date NOT NULL,
    unit_acquisition_cost_minor bigint NOT NULL,
    currency character(3) DEFAULT 'GHS'::bpchar NOT NULL,
    source_row_count integer NOT NULL,
    accepted_row_count integer NOT NULL,
    encrypted_data_key bytea NOT NULL,
    kms_key_version character varying(300) NOT NULL,
    crypto_version integer DEFAULT 1 NOT NULL,
    uploaded_by_actor_id uuid NOT NULL,
    imported_at timestamp(6) with time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    created_at timestamp(6) with time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    CONSTRAINT inventory_batch_all_rows_accepted CHECK (((source_row_count > 0) AND (accepted_row_count = source_row_count))),
    CONSTRAINT inventory_batch_cost_nonnegative CHECK ((unit_acquisition_cost_minor >= 0)),
    CONSTRAINT inventory_batch_crypto_version_positive CHECK ((crypto_version > 0)),
    CONSTRAINT inventory_batch_encrypted_key_not_empty CHECK ((octet_length(encrypted_data_key) > 0)),
    CONSTRAINT inventory_batch_ghs CHECK ((currency = 'GHS'::bpchar)),
    CONSTRAINT inventory_batch_kms_key_not_blank CHECK ((length(btrim((kms_key_version)::text)) > 0)),
    CONSTRAINT inventory_batch_vendor_name_not_blank CHECK ((length(btrim((vendor_name)::text)) > 0)),
    CONSTRAINT inventory_batch_vendor_reference_not_blank CHECK ((length(btrim((vendor_reference)::text)) > 0))
);

COMMENT ON TABLE inventory_batch IS 'Only successfully committed atomic imports are persisted. Failed previews create no batch.';

CREATE TABLE inventory_event (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    voucher_id uuid NOT NULL,
    event_type character varying(80) NOT NULL,
    previous_availability voucher_availability,
    resulting_availability voucher_availability NOT NULL,
    source_type character varying(80) NOT NULL,
    source_id character varying(160) NOT NULL,
    actor_id uuid,
    safe_metadata jsonb DEFAULT '{}'::jsonb NOT NULL,
    created_at timestamp(6) with time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    CONSTRAINT inventory_event_source_id_not_blank CHECK ((length(btrim((source_id)::text)) > 0)),
    CONSTRAINT inventory_event_source_type_not_blank CHECK ((length(btrim((source_type)::text)) > 0)),
    CONSTRAINT inventory_event_type_not_blank CHECK ((length(btrim((event_type)::text)) > 0))
);

CREATE TABLE inventory_reservation (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    order_id uuid NOT NULL,
    payment_attempt_id uuid NOT NULL,
    product_id uuid NOT NULL,
    state inventory_reservation_state DEFAULT 'ACTIVE'::inventory_reservation_state NOT NULL,
    expires_at timestamp(6) with time zone NOT NULL,
    version integer DEFAULT 1 NOT NULL,
    created_at timestamp(6) with time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    updated_at timestamp(6) with time zone NOT NULL,
    CONSTRAINT inventory_reservation_expiry_valid CHECK ((expires_at > created_at)),
    CONSTRAINT inventory_reservation_version_positive CHECK ((version > 0))
);

CREATE TABLE inventory_reservation_item (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    reservation_id uuid NOT NULL,
    voucher_id uuid NOT NULL,
    created_at timestamp(6) with time zone DEFAULT CURRENT_TIMESTAMP NOT NULL
);

CREATE TABLE ledger_entry (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    wallet_account_id uuid NOT NULL,
    order_id uuid,
    payment_attempt_id uuid,
    type ledger_entry_type NOT NULL,
    amount_minor bigint NOT NULL,
    currency character(3) DEFAULT 'GHS'::bpchar NOT NULL,
    source_type character varying(80) NOT NULL,
    source_id character varying(160) NOT NULL,
    safe_metadata jsonb DEFAULT '{}'::jsonb NOT NULL,
    created_at timestamp(6) with time zone DEFAULT CURRENT_TIMESTAMP NOT NULL
);

CREATE TABLE "order" (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    public_reference character varying(32) NOT NULL,
    tenant_id uuid NOT NULL,
    agent_id uuid NOT NULL,
    channel_type order_channel_type NOT NULL,
    channel_id_snapshot character varying(80) NOT NULL,
    product_id uuid NOT NULL,
    quantity integer NOT NULL,
    currency character(3) DEFAULT 'GHS'::bpchar NOT NULL,
    base_total_minor bigint NOT NULL,
    retail_total_minor bigint NOT NULL,
    agent_profit_total_minor bigint NOT NULL,
    delivery_phone_ciphertext bytea NOT NULL,
    delivery_phone_fingerprint bytea NOT NULL,
    delivery_phone_mask character varying(32) NOT NULL,
    delivery_email_ciphertext bytea,
    delivery_email_fingerprint bytea,
    delivery_email_mask character varying(160),
    payer_phone_ciphertext bytea,
    payer_phone_fingerprint bytea,
    payer_phone_mask character varying(32),
    payer_network character varying(40),
    contact_encryption_key_id character varying(100) NOT NULL,
    contact_format_version integer DEFAULT 1 NOT NULL,
    price_expires_at timestamp(6) with time zone NOT NULL,
    accepted_payment_attempt_id uuid,
    payment_state order_payment_state DEFAULT 'UNPAID'::order_payment_state NOT NULL,
    fulfillment_state order_fulfillment_state DEFAULT 'PENDING'::order_fulfillment_state NOT NULL,
    version integer DEFAULT 1 NOT NULL,
    created_at timestamp(6) with time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    updated_at timestamp(6) with time zone NOT NULL,
    CONSTRAINT order_amounts_valid CHECK (((base_total_minor >= 0) AND (agent_profit_total_minor >= 0) AND (retail_total_minor = (base_total_minor + agent_profit_total_minor)))),
    CONSTRAINT order_contact_email_complete CHECK ((((delivery_email_ciphertext IS NULL) AND (delivery_email_fingerprint IS NULL) AND (delivery_email_mask IS NULL)) OR ((delivery_email_ciphertext IS NOT NULL) AND (delivery_email_fingerprint IS NOT NULL) AND (delivery_email_mask IS NOT NULL)))),
    CONSTRAINT order_contact_format_version_positive CHECK ((contact_format_version > 0)),
    CONSTRAINT order_currency_ghs CHECK ((currency = 'GHS'::bpchar)),
    CONSTRAINT order_identity_not_blank CHECK (((length(btrim((public_reference)::text)) > 0) AND (length(btrim((channel_id_snapshot)::text)) > 0) AND (length(btrim((payer_network)::text)) > 0) AND (length(btrim((contact_encryption_key_id)::text)) > 0))),
    CONSTRAINT order_price_expiry_valid CHECK ((price_expires_at > created_at)),
    CONSTRAINT order_quantity_allowed CHECK (((quantity >= 1) AND (quantity <= 5))),
    CONSTRAINT order_version_positive CHECK ((version > 0))
);

CREATE TABLE order_item (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    order_id uuid NOT NULL,
    "position" integer NOT NULL,
    product_id uuid NOT NULL,
    base_unit_price_minor bigint NOT NULL,
    retail_unit_price_minor bigint NOT NULL,
    agent_profit_unit_minor bigint NOT NULL,
    fulfillment_state order_item_fulfillment_state DEFAULT 'PENDING'::order_item_fulfillment_state NOT NULL,
    created_at timestamp(6) with time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    updated_at timestamp(6) with time zone NOT NULL,
    CONSTRAINT order_item_amounts_valid CHECK (((base_unit_price_minor >= 0) AND (agent_profit_unit_minor >= 0) AND (retail_unit_price_minor = (base_unit_price_minor + agent_profit_unit_minor)))),
    CONSTRAINT order_item_position_allowed CHECK ((("position" >= 1) AND ("position" <= 5)))
);

CREATE TABLE otp_challenge (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    purpose otp_purpose NOT NULL,
    agent_id uuid,
    phone_ciphertext bytea NOT NULL,
    phone_fingerprint bytea NOT NULL,
    phone_mask character varying(32) NOT NULL,
    encryption_key_id character varying(100) NOT NULL,
    format_version integer DEFAULT 1 NOT NULL,
    verifier_fingerprint bytea NOT NULL,
    attempt_count integer DEFAULT 0 NOT NULL,
    max_attempts integer NOT NULL,
    expires_at timestamp(6) with time zone NOT NULL,
    consumed_at timestamp(6) with time zone,
    completion_token_fingerprint bytea,
    completion_expires_at timestamp(6) with time zone,
    completed_at timestamp(6) with time zone,
    created_at timestamp(6) with time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    CONSTRAINT otp_challenge_attempts_valid CHECK (((attempt_count >= 0) AND (max_attempts > 0) AND (attempt_count <= max_attempts))),
    CONSTRAINT otp_challenge_completion_pair CHECK (((completion_token_fingerprint IS NULL) = (completion_expires_at IS NULL))),
    CONSTRAINT otp_challenge_format_version_positive CHECK ((format_version > 0)),
    CONSTRAINT otp_challenge_phone_ciphertext_not_empty CHECK ((octet_length(phone_ciphertext) > 0)),
    CONSTRAINT otp_challenge_phone_fingerprint_not_empty CHECK ((octet_length(phone_fingerprint) > 0)),
    CONSTRAINT otp_challenge_verifier_not_empty CHECK ((octet_length(verifier_fingerprint) > 0))
);

CREATE TABLE outbox_event (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    event_type character varying(100) NOT NULL,
    aggregate_type character varying(80) NOT NULL,
    aggregate_id character varying(160) NOT NULL,
    aggregate_version integer NOT NULL,
    payload jsonb DEFAULT '{}'::jsonb NOT NULL,
    state outbox_state DEFAULT 'PENDING'::outbox_state NOT NULL,
    attempt_count integer DEFAULT 0 NOT NULL,
    available_at timestamp(6) with time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    claimed_at timestamp(6) with time zone,
    claim_token uuid,
    dispatched_at timestamp(6) with time zone,
    last_error character varying(1000),
    created_at timestamp(6) with time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    lease_until timestamp(6) with time zone,
    CONSTRAINT outbox_event_attempt_count_nonnegative CHECK ((attempt_count >= 0)),
    CONSTRAINT outbox_event_claim_state_valid CHECK (((state = 'CLAIMED'::outbox_state) = ((claimed_at IS NOT NULL) AND (claim_token IS NOT NULL) AND (lease_until IS NOT NULL)))),
    CONSTRAINT outbox_event_dispatch_state_valid CHECK (((state = 'DISPATCHED'::outbox_state) = (dispatched_at IS NOT NULL))),
    CONSTRAINT outbox_event_identity_not_blank CHECK (((length(btrim((event_type)::text)) > 0) AND (length(btrim((aggregate_type)::text)) > 0) AND (length(btrim((aggregate_id)::text)) > 0))),
    CONSTRAINT outbox_event_version_positive CHECK ((aggregate_version > 0))
);

CREATE TABLE payment_attempt (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    order_id uuid NOT NULL,
    attempt_number integer NOT NULL,
    provider character varying(40) DEFAULT 'PAYSTACK'::character varying NOT NULL,
    provider_reference character varying(80) NOT NULL,
    synthetic_email_ciphertext bytea NOT NULL,
    synthetic_email_mask character varying(160) NOT NULL,
    expected_amount_minor bigint NOT NULL,
    currency character(3) DEFAULT 'GHS'::bpchar NOT NULL,
    state payment_attempt_state DEFAULT 'CREATED'::payment_attempt_state NOT NULL,
    classification payment_attempt_classification DEFAULT 'PENDING'::payment_attempt_classification NOT NULL,
    provider_transaction_id character varying(120),
    authorization_expires_at timestamp(6) with time zone NOT NULL,
    next_reconciliation_at timestamp(6) with time zone,
    version integer DEFAULT 1 NOT NULL,
    created_at timestamp(6) with time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    updated_at timestamp(6) with time zone NOT NULL,
    authorization_display_text character varying(500),
    initialized_at timestamp(6) with time zone,
    last_verified_at timestamp(6) with time zone,
    provider_status character varying(80),
    provider_access_code character varying(160),
    CONSTRAINT payment_attempt_amount_nonnegative CHECK ((expected_amount_minor >= 0)),
    CONSTRAINT payment_attempt_authorization_expiry_valid CHECK ((authorization_expires_at > created_at)),
    CONSTRAINT payment_attempt_currency_ghs CHECK ((currency = 'GHS'::bpchar)),
    CONSTRAINT payment_attempt_identity_not_blank CHECK (((length(btrim((provider)::text)) > 0) AND (length(btrim((provider_reference)::text)) > 0))),
    CONSTRAINT payment_attempt_number_allowed CHECK (((attempt_number >= 1) AND (attempt_number <= 3))),
    CONSTRAINT payment_attempt_version_positive CHECK ((version > 0))
);

CREATE TABLE payment_event (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    payment_attempt_id uuid,
    provider character varying(40) DEFAULT 'PAYSTACK'::character varying NOT NULL,
    provider_event_identity character varying(128) NOT NULL,
    event_type character varying(100) NOT NULL,
    provider_reference character varying(80),
    provider_transaction_id character varying(120),
    reported_amount_minor bigint,
    reported_currency character(3),
    payload_fingerprint bytea NOT NULL,
    safe_metadata jsonb DEFAULT '{}'::jsonb NOT NULL,
    processing_state payment_event_processing_state DEFAULT 'RECEIVED'::payment_event_processing_state NOT NULL,
    processed_at timestamp(6) with time zone,
    received_at timestamp(6) with time zone DEFAULT CURRENT_TIMESTAMP NOT NULL
);

CREATE TABLE product (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    code character varying(40) NOT NULL,
    name character varying(120) NOT NULL,
    scope_disclosure text NOT NULL,
    disclosure_version integer DEFAULT 1 NOT NULL,
    status product_status DEFAULT 'UNAVAILABLE'::product_status NOT NULL,
    display_order integer NOT NULL,
    created_at timestamp(6) with time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    updated_at timestamp(6) with time zone NOT NULL,
    CONSTRAINT product_code_format CHECK (((code)::text ~ '^[A-Z][A-Z0-9_]*$'::text)),
    CONSTRAINT product_disclosure_version_positive CHECK ((disclosure_version > 0)),
    CONSTRAINT product_display_order_positive CHECK ((display_order > 0)),
    CONSTRAINT product_name_not_blank CHECK ((length(btrim((name)::text)) > 0)),
    CONSTRAINT product_scope_disclosure_not_blank CHECK ((length(btrim(scope_disclosure)) > 0))
);

CREATE TABLE product_pricing_policy (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    product_id uuid NOT NULL,
    base_price_minor bigint NOT NULL,
    maximum_retail_price_minor bigint NOT NULL,
    currency character(3) DEFAULT 'GHS'::bpchar NOT NULL,
    effective_from timestamp(6) with time zone NOT NULL,
    effective_to timestamp(6) with time zone,
    reason character varying(500) NOT NULL,
    created_at timestamp(6) with time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    updated_at timestamp(6) with time zone NOT NULL,
    CONSTRAINT product_pricing_policy_ghs CHECK ((currency = 'GHS'::bpchar)),
    CONSTRAINT product_pricing_policy_nonnegative CHECK (((base_price_minor >= 0) AND (maximum_retail_price_minor >= 0))),
    CONSTRAINT product_pricing_policy_reason_not_blank CHECK ((length(btrim((reason)::text)) > 0)),
    CONSTRAINT product_pricing_policy_valid_range CHECK ((maximum_retail_price_minor >= base_price_minor)),
    CONSTRAINT product_pricing_policy_valid_window CHECK (((effective_to IS NULL) OR (effective_to > effective_from)))
);

CREATE TABLE refund (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    payment_attempt_id uuid NOT NULL,
    order_id uuid NOT NULL,
    amount_minor bigint NOT NULL,
    currency character(3) DEFAULT 'GHS'::bpchar NOT NULL,
    reason character varying(80) NOT NULL,
    state refund_state DEFAULT 'REQUESTED'::refund_state NOT NULL,
    provider_reference character varying(160),
    safe_metadata jsonb DEFAULT '{}'::jsonb NOT NULL,
    requested_at timestamp(6) with time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    approved_at timestamp(6) with time zone,
    approved_by_id uuid,
    created_at timestamp(6) with time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    updated_at timestamp(6) with time zone NOT NULL,
    submission_key character varying(160),
    attempt_count integer DEFAULT 0 NOT NULL,
    next_reconciliation_at timestamp(6) with time zone,
    last_error character varying(1000)
);

CREATE TABLE session (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    agent_id uuid,
    internal_user_id uuid,
    token_fingerprint bytea NOT NULL,
    authentication_strength character varying(40) NOT NULL,
    authenticated_at timestamp(6) with time zone NOT NULL,
    step_up_at timestamp(6) with time zone,
    expires_at timestamp(6) with time zone NOT NULL,
    last_seen_at timestamp(6) with time zone,
    revoked_at timestamp(6) with time zone,
    created_at timestamp(6) with time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    CONSTRAINT session_authentication_clock_skew CHECK ((authenticated_at <= (created_at + '00:05:00'::interval))),
    CONSTRAINT session_authentication_strength_allowed CHECK (authentication_strength IN ('PRIMARY', 'MFA', 'OTP', 'PHISHING_RESISTANT')),
    CONSTRAINT session_exactly_one_actor CHECK ((num_nonnulls(agent_id, internal_user_id) = 1)),
    CONSTRAINT session_step_up_after_authentication CHECK (((step_up_at IS NULL) OR (step_up_at >= authenticated_at))),
    CONSTRAINT session_token_fingerprint_length CHECK ((octet_length(token_fingerprint) = 32)),
    CONSTRAINT session_valid_expiry CHECK ((expires_at > created_at))
);

CREATE TABLE transfer_attempt (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    withdrawal_id uuid NOT NULL,
    provider_reference character varying(50) NOT NULL,
    recipient_code character varying(100) NOT NULL,
    transfer_code character varying(100),
    provider_status character varying(40) NOT NULL,
    created_at timestamp(6) with time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    updated_at timestamp(6) with time zone NOT NULL
);

CREATE TABLE transfer_recipient (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    agent_id uuid NOT NULL,
    network character varying(32) NOT NULL,
    phone_mask character varying(32) NOT NULL,
    recipient_code character varying(100) NOT NULL,
    active boolean DEFAULT true NOT NULL,
    created_at timestamp(6) with time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    updated_at timestamp(6) with time zone NOT NULL,
    phone_fingerprint bytea NOT NULL,
    account_name character varying(120),
    phone_ciphertext bytea
);

CREATE TABLE voucher (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    batch_id uuid NOT NULL,
    product_id uuid NOT NULL,
    serial_ciphertext bytea NOT NULL,
    serial_nonce bytea NOT NULL,
    serial_auth_tag bytea NOT NULL,
    serial_fingerprint bytea NOT NULL,
    serial_mask character varying(64) NOT NULL,
    serial_key_version character varying(300) NOT NULL,
    pin_ciphertext bytea NOT NULL,
    pin_nonce bytea NOT NULL,
    pin_auth_tag bytea NOT NULL,
    pin_fingerprint bytea NOT NULL,
    pin_mask character varying(32) NOT NULL,
    pin_key_version character varying(300) NOT NULL,
    crypto_version integer DEFAULT 1 NOT NULL,
    availability voucher_availability DEFAULT 'AVAILABLE'::voucher_availability NOT NULL,
    dispute_disposition voucher_dispute_disposition DEFAULT 'NONE'::voucher_dispute_disposition NOT NULL,
    version integer DEFAULT 1 NOT NULL,
    created_at timestamp(6) with time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    updated_at timestamp(6) with time zone NOT NULL,
    CONSTRAINT voucher_crypto_version_positive CHECK ((crypto_version > 0)),
    CONSTRAINT voucher_disposition_requires_sale CHECK (((dispute_disposition = 'NONE'::voucher_dispute_disposition) OR (availability = 'SOLD'::voucher_availability))),
    CONSTRAINT voucher_pin_auth_tag_length CHECK ((octet_length(pin_auth_tag) = 16)),
    CONSTRAINT voucher_pin_ciphertext_not_empty CHECK ((octet_length(pin_ciphertext) > 0)),
    CONSTRAINT voucher_pin_fingerprint_length CHECK ((octet_length(pin_fingerprint) = 32)),
    CONSTRAINT voucher_pin_key_not_blank CHECK ((length(btrim((pin_key_version)::text)) > 0)),
    CONSTRAINT voucher_pin_mask_not_blank CHECK ((length(btrim((pin_mask)::text)) > 0)),
    CONSTRAINT voucher_pin_nonce_length CHECK ((octet_length(pin_nonce) = 12)),
    CONSTRAINT voucher_serial_auth_tag_length CHECK ((octet_length(serial_auth_tag) = 16)),
    CONSTRAINT voucher_serial_ciphertext_not_empty CHECK ((octet_length(serial_ciphertext) > 0)),
    CONSTRAINT voucher_serial_fingerprint_length CHECK ((octet_length(serial_fingerprint) = 32)),
    CONSTRAINT voucher_serial_key_not_blank CHECK ((length(btrim((serial_key_version)::text)) > 0)),
    CONSTRAINT voucher_serial_mask_not_blank CHECK ((length(btrim((serial_mask)::text)) > 0)),
    CONSTRAINT voucher_serial_nonce_length CHECK ((octet_length(serial_nonce) = 12)),
    CONSTRAINT voucher_version_positive CHECK ((version > 0))
);

CREATE TABLE voucher_allocation (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    order_item_id uuid NOT NULL,
    voucher_id uuid NOT NULL,
    type voucher_allocation_type DEFAULT 'ORIGINAL'::voucher_allocation_type NOT NULL,
    allocated_at timestamp(6) with time zone DEFAULT CURRENT_TIMESTAMP NOT NULL
);

CREATE TABLE wallet_account (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    agent_id uuid NOT NULL,
    currency character(3) DEFAULT 'GHS'::bpchar NOT NULL,
    version integer DEFAULT 1 NOT NULL,
    created_at timestamp(6) with time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    updated_at timestamp(6) with time zone NOT NULL
);

CREATE TABLE wallet_hold (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    wallet_account_id uuid NOT NULL,
    withdrawal_id uuid NOT NULL,
    amount_minor bigint NOT NULL,
    currency character(3) DEFAULT 'GHS'::bpchar NOT NULL,
    state wallet_hold_state DEFAULT 'ACTIVE'::wallet_hold_state NOT NULL,
    released_at timestamp(6) with time zone,
    consumed_at timestamp(6) with time zone,
    created_at timestamp(6) with time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    CONSTRAINT wallet_hold_amount_positive CHECK ((amount_minor > 0)),
    CONSTRAINT wallet_hold_currency_allowed CHECK ((currency = 'GHS'::bpchar)),
    CONSTRAINT wallet_hold_state_timestamps_valid CHECK ((((state = 'ACTIVE'::wallet_hold_state) AND (released_at IS NULL) AND (consumed_at IS NULL)) OR ((state = 'RELEASED'::wallet_hold_state) AND (released_at IS NOT NULL) AND (consumed_at IS NULL)) OR ((state = 'CONSUMED'::wallet_hold_state) AND (released_at IS NULL) AND (consumed_at IS NOT NULL))))
);

CREATE TABLE withdrawal (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    agent_id uuid NOT NULL,
    wallet_account_id uuid NOT NULL,
    destination_mask character varying(160) NOT NULL,
    network character varying(32) NOT NULL,
    net_amount_minor bigint NOT NULL,
    fee_amount_minor bigint NOT NULL,
    hold_amount_minor bigint NOT NULL,
    currency character(3) DEFAULT 'GHS'::bpchar NOT NULL,
    state withdrawal_state DEFAULT 'REQUESTED'::withdrawal_state NOT NULL,
    approved_by_id uuid,
    decision_reason character varying(500),
    requested_at timestamp(6) with time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    decided_at timestamp(6) with time zone,
    created_at timestamp(6) with time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    updated_at timestamp(6) with time zone NOT NULL,
    manual_paid_at timestamp(6) with time zone,
    manual_paid_by_id uuid,
    manual_reference character varying(200),
    payout_method withdrawal_payout_method DEFAULT 'PAYSTACK'::withdrawal_payout_method NOT NULL,
    CONSTRAINT withdrawal_currency_allowed CHECK ((currency = 'GHS'::bpchar)),
    CONSTRAINT withdrawal_fee_amount_allowed CHECK ((fee_amount_minor = 100)),
    CONSTRAINT withdrawal_hold_amount_matches CHECK ((hold_amount_minor = (net_amount_minor + fee_amount_minor))),
    CONSTRAINT withdrawal_net_amount_range CHECK (((net_amount_minor >= 1000) AND (net_amount_minor <= 5000000))),
    CONSTRAINT withdrawal_network_allowed CHECK (network IN ('MTN', 'TELECEL', 'AIRTELTIGO'))
);

ALTER TABLE agent_onboarding
    ADD CONSTRAINT agent_onboarding_pkey PRIMARY KEY (id);

ALTER TABLE agent
    ADD CONSTRAINT agent_pkey PRIMARY KEY (id);

ALTER TABLE agent_pricing_override
    ADD CONSTRAINT agent_pricing_override_no_overlap EXCLUDE USING gist (agent_id WITH =, product_id WITH =, tstzrange(effective_from, COALESCE(effective_to, 'infinity'::timestamp with time zone), '[)'::text) WITH &&);

ALTER TABLE agent_pricing_override
    ADD CONSTRAINT agent_pricing_override_pkey PRIMARY KEY (id);

ALTER TABLE agent_product_price
    ADD CONSTRAINT agent_product_price_pkey PRIMARY KEY (id);

ALTER TABLE agent_tenant
    ADD CONSTRAINT agent_tenant_pkey PRIMARY KEY (id);

ALTER TABLE audit_event
    ADD CONSTRAINT audit_event_pkey PRIMARY KEY (id);

ALTER TABLE buyer_recovery_challenge
    ADD CONSTRAINT buyer_recovery_challenge_pkey PRIMARY KEY (id);

ALTER TABLE buyer_recovery_event
    ADD CONSTRAINT buyer_recovery_event_pkey PRIMARY KEY (id);

ALTER TABLE delivery_attempt
    ADD CONSTRAINT delivery_attempt_pkey PRIMARY KEY (id);

ALTER TABLE delivery_message
    ADD CONSTRAINT delivery_message_pkey PRIMARY KEY (id);

ALTER TABLE idempotency_record
    ADD CONSTRAINT idempotency_record_pkey PRIMARY KEY (id);

ALTER TABLE internal_auth_ceremony
    ADD CONSTRAINT internal_auth_ceremony_pkey PRIMARY KEY (id);

ALTER TABLE internal_credential
    ADD CONSTRAINT internal_credential_pkey PRIMARY KEY (id);

ALTER TABLE internal_enrollment_token
    ADD CONSTRAINT internal_enrollment_token_pkey PRIMARY KEY (id);

ALTER TABLE internal_user
    ADD CONSTRAINT internal_user_pkey PRIMARY KEY (id);

ALTER TABLE inventory_batch
    ADD CONSTRAINT inventory_batch_pkey PRIMARY KEY (id);

ALTER TABLE inventory_event
    ADD CONSTRAINT inventory_event_pkey PRIMARY KEY (id);

ALTER TABLE inventory_reservation_item
    ADD CONSTRAINT inventory_reservation_item_pkey PRIMARY KEY (id);

ALTER TABLE inventory_reservation
    ADD CONSTRAINT inventory_reservation_pkey PRIMARY KEY (id);

ALTER TABLE ledger_entry
    ADD CONSTRAINT ledger_entry_pkey PRIMARY KEY (id);

ALTER TABLE order_item
    ADD CONSTRAINT order_item_pkey PRIMARY KEY (id);

ALTER TABLE "order"
    ADD CONSTRAINT order_pkey PRIMARY KEY (id);

ALTER TABLE otp_challenge
    ADD CONSTRAINT otp_challenge_pkey PRIMARY KEY (id);

ALTER TABLE outbox_event
    ADD CONSTRAINT outbox_event_pkey PRIMARY KEY (id);

ALTER TABLE payment_attempt
    ADD CONSTRAINT payment_attempt_pkey PRIMARY KEY (id);

ALTER TABLE payment_event
    ADD CONSTRAINT payment_event_pkey PRIMARY KEY (id);

ALTER TABLE product
    ADD CONSTRAINT product_pkey PRIMARY KEY (id);

ALTER TABLE product_pricing_policy
    ADD CONSTRAINT product_pricing_policy_no_overlap EXCLUDE USING gist (product_id WITH =, tstzrange(effective_from, COALESCE(effective_to, 'infinity'::timestamp with time zone), '[)'::text) WITH &&);

ALTER TABLE product_pricing_policy
    ADD CONSTRAINT product_pricing_policy_pkey PRIMARY KEY (id);

ALTER TABLE refund
    ADD CONSTRAINT refund_pkey PRIMARY KEY (id);

ALTER TABLE session
    ADD CONSTRAINT session_pkey PRIMARY KEY (id);

ALTER TABLE transfer_attempt
    ADD CONSTRAINT transfer_attempt_pkey PRIMARY KEY (id);

ALTER TABLE transfer_recipient
    ADD CONSTRAINT transfer_recipient_pkey PRIMARY KEY (id);

ALTER TABLE voucher_allocation
    ADD CONSTRAINT voucher_allocation_pkey PRIMARY KEY (id);

ALTER TABLE voucher
    ADD CONSTRAINT voucher_pkey PRIMARY KEY (id);

ALTER TABLE wallet_account
    ADD CONSTRAINT wallet_account_pkey PRIMARY KEY (id);

ALTER TABLE wallet_hold
    ADD CONSTRAINT wallet_hold_pkey PRIMARY KEY (id);

ALTER TABLE withdrawal
    ADD CONSTRAINT withdrawal_pkey PRIMARY KEY (id);

CREATE UNIQUE INDEX agent_onboarding_agent_id_key ON agent_onboarding USING btree (agent_id);

CREATE UNIQUE INDEX agent_phone_fingerprint_key ON agent USING btree (phone_fingerprint);

CREATE INDEX agent_pricing_override_agent_id_product_id_effective_from_idx ON agent_pricing_override USING btree (agent_id, product_id, effective_from);

CREATE UNIQUE INDEX agent_product_price_agent_id_product_id_key ON agent_product_price USING btree (agent_id, product_id);

CREATE INDEX agent_product_price_product_id_idx ON agent_product_price USING btree (product_id);

CREATE UNIQUE INDEX agent_slug_key ON agent USING btree (slug);

CREATE INDEX agent_status_idx ON agent USING btree (status);

CREATE UNIQUE INDEX agent_tenant_id_key ON agent USING btree (tenant_id);

CREATE UNIQUE INDEX agent_web_sales_id_key ON agent USING btree (web_sales_id);

CREATE INDEX audit_event_actor_internal_user_id_created_at_idx ON audit_event USING btree (actor_internal_user_id, created_at);

CREATE INDEX audit_event_entity_type_entity_id_created_at_idx ON audit_event USING btree (entity_type, entity_id, created_at);

CREATE INDEX buyer_recovery_challenge_expires_at_consumed_at_idx ON buyer_recovery_challenge USING btree (expires_at, consumed_at);

CREATE INDEX buyer_recovery_challenge_order_id_expires_at_idx ON buyer_recovery_challenge USING btree (order_id, expires_at);

CREATE UNIQUE INDEX buyer_recovery_challenge_recovery_token_fingerprint_key ON buyer_recovery_challenge USING btree (recovery_token_fingerprint);

CREATE INDEX buyer_recovery_event_challenge_id_created_at_idx ON buyer_recovery_event USING btree (challenge_id, created_at);

CREATE INDEX buyer_recovery_event_order_id_created_at_idx ON buyer_recovery_event USING btree (order_id, created_at);

CREATE UNIQUE INDEX delivery_attempt_delivery_message_id_attempt_number_key ON delivery_attempt USING btree (delivery_message_id, attempt_number);

CREATE INDEX delivery_attempt_delivery_message_id_created_at_idx ON delivery_attempt USING btree (delivery_message_id, created_at);

CREATE UNIQUE INDEX delivery_attempt_stable_client_reference_key ON delivery_attempt USING btree (stable_client_reference);

CREATE INDEX delivery_attempt_state_created_at_idx ON delivery_attempt USING btree (state, created_at);

CREATE INDEX delivery_message_order_id_channel_idx ON delivery_message USING btree (order_id, channel);

CREATE UNIQUE INDEX delivery_message_stable_client_reference_key ON delivery_message USING btree (stable_client_reference);

CREATE INDEX delivery_message_state_next_attempt_at_idx ON delivery_message USING btree (state, next_attempt_at);

CREATE INDEX idempotency_record_expires_at_idx ON idempotency_record USING btree (expires_at);

CREATE UNIQUE INDEX idempotency_record_scope_key_key ON idempotency_record USING btree (scope, key);

CREATE UNIQUE INDEX internal_auth_ceremony_challenge_key ON internal_auth_ceremony USING btree (challenge);

CREATE INDEX internal_auth_ceremony_internal_user_id_expires_at_idx ON internal_auth_ceremony USING btree (internal_user_id, expires_at);

CREATE INDEX internal_auth_ceremony_type_expires_at_idx ON internal_auth_ceremony USING btree (type, expires_at);

CREATE UNIQUE INDEX internal_credential_credential_id_key ON internal_credential USING btree (credential_id);

CREATE INDEX internal_credential_internal_user_id_revoked_at_idx ON internal_credential USING btree (internal_user_id, revoked_at);

CREATE INDEX internal_enrollment_token_internal_user_id_expires_at_idx ON internal_enrollment_token USING btree (internal_user_id, expires_at);

CREATE UNIQUE INDEX internal_enrollment_token_one_unconsumed_per_user ON internal_enrollment_token USING btree (internal_user_id) WHERE (consumed_at IS NULL);

CREATE UNIQUE INDEX internal_enrollment_token_token_fingerprint_key ON internal_enrollment_token USING btree (token_fingerprint);

CREATE INDEX internal_user_status_role_idx ON internal_user USING btree (status, role);

CREATE UNIQUE INDEX inventory_batch_id_product_id_key ON inventory_batch USING btree (id, product_id);

CREATE INDEX inventory_batch_product_id_acquisition_date_imported_at_idx ON inventory_batch USING btree (product_id, acquisition_date, imported_at);

CREATE INDEX inventory_event_event_type_created_at_idx ON inventory_event USING btree (event_type, created_at);

CREATE INDEX inventory_event_voucher_id_created_at_idx ON inventory_event USING btree (voucher_id, created_at);

CREATE UNIQUE INDEX inventory_event_voucher_id_source_type_source_id_key ON inventory_event USING btree (voucher_id, source_type, source_id);

CREATE UNIQUE INDEX inventory_reservation_item_reservation_id_voucher_id_key ON inventory_reservation_item USING btree (reservation_id, voucher_id);

CREATE INDEX inventory_reservation_item_voucher_id_idx ON inventory_reservation_item USING btree (voucher_id);

CREATE INDEX inventory_reservation_order_id_created_at_idx ON inventory_reservation USING btree (order_id, created_at);

CREATE UNIQUE INDEX inventory_reservation_payment_attempt_id_key ON inventory_reservation USING btree (payment_attempt_id);

CREATE INDEX inventory_reservation_state_expires_at_idx ON inventory_reservation USING btree (state, expires_at);

CREATE INDEX ledger_entry_order_id_idx ON ledger_entry USING btree (order_id);

CREATE INDEX ledger_entry_wallet_account_id_created_at_idx ON ledger_entry USING btree (wallet_account_id, created_at);

CREATE UNIQUE INDEX ledger_entry_wallet_account_id_source_type_source_id_key ON ledger_entry USING btree (wallet_account_id, source_type, source_id);

CREATE UNIQUE INDEX order_accepted_payment_attempt_id_key ON "order" USING btree (accepted_payment_attempt_id);

CREATE INDEX order_agent_id_created_at_idx ON "order" USING btree (agent_id, created_at);

CREATE UNIQUE INDEX order_item_order_id_position_key ON order_item USING btree (order_id, "position");

CREATE INDEX order_item_product_id_created_at_idx ON order_item USING btree (product_id, created_at);

CREATE INDEX order_product_id_created_at_idx ON "order" USING btree (product_id, created_at);

CREATE UNIQUE INDEX order_public_reference_key ON "order" USING btree (public_reference);

CREATE INDEX order_tenant_id_created_at_idx ON "order" USING btree (tenant_id, created_at);

CREATE INDEX otp_challenge_agent_id_purpose_expires_at_idx ON otp_challenge USING btree (agent_id, purpose, expires_at);

CREATE UNIQUE INDEX otp_challenge_completion_token_fingerprint_key ON otp_challenge USING btree (completion_token_fingerprint);

CREATE INDEX otp_challenge_phone_fingerprint_purpose_expires_at_idx ON otp_challenge USING btree (phone_fingerprint, purpose, expires_at);

CREATE UNIQUE INDEX outbox_event_aggregate_type_aggregate_id_aggregate_version__key ON outbox_event USING btree (aggregate_type, aggregate_id, aggregate_version, event_type);

CREATE INDEX outbox_event_aggregate_type_aggregate_id_idx ON outbox_event USING btree (aggregate_type, aggregate_id);

CREATE INDEX outbox_event_state_available_at_idx ON outbox_event USING btree (state, available_at);

CREATE UNIQUE INDEX payment_attempt_one_nonterminal_per_order ON payment_attempt USING btree (order_id) WHERE (state = ANY (ARRAY['CREATED'::payment_attempt_state, 'PENDING_AUTHORIZATION'::payment_attempt_state, 'VERIFYING'::payment_attempt_state, 'RECONCILING'::payment_attempt_state]));

CREATE UNIQUE INDEX payment_attempt_order_id_attempt_number_key ON payment_attempt USING btree (order_id, attempt_number);

CREATE UNIQUE INDEX payment_attempt_provider_reference_key ON payment_attempt USING btree (provider_reference);

CREATE INDEX payment_attempt_state_next_reconciliation_at_idx ON payment_attempt USING btree (state, next_reconciliation_at);

CREATE INDEX payment_event_payment_attempt_id_received_at_idx ON payment_event USING btree (payment_attempt_id, received_at);

CREATE INDEX payment_event_processing_state_received_at_idx ON payment_event USING btree (processing_state, received_at);

CREATE UNIQUE INDEX payment_event_provider_event_identity_key ON payment_event USING btree (provider_event_identity);

CREATE UNIQUE INDEX product_code_key ON product USING btree (code);

CREATE INDEX product_pricing_policy_product_id_effective_from_idx ON product_pricing_policy USING btree (product_id, effective_from);

CREATE INDEX product_status_display_order_idx ON product USING btree (status, display_order);

CREATE INDEX refund_order_id_created_at_idx ON refund USING btree (order_id, created_at);

CREATE UNIQUE INDEX refund_payment_attempt_id_key ON refund USING btree (payment_attempt_id);

CREATE UNIQUE INDEX refund_provider_reference_key ON refund USING btree (provider_reference);

CREATE INDEX refund_state_next_reconciliation_at_idx ON refund USING btree (state, next_reconciliation_at);

CREATE INDEX refund_state_requested_at_idx ON refund USING btree (state, requested_at);

CREATE UNIQUE INDEX refund_submission_key_key ON refund USING btree (submission_key);

CREATE INDEX session_agent_id_expires_at_idx ON session USING btree (agent_id, expires_at);

CREATE INDEX session_internal_user_id_expires_at_idx ON session USING btree (internal_user_id, expires_at);

CREATE UNIQUE INDEX session_token_fingerprint_key ON session USING btree (token_fingerprint);

CREATE UNIQUE INDEX transfer_attempt_provider_reference_key ON transfer_attempt USING btree (provider_reference);

CREATE UNIQUE INDEX transfer_attempt_transfer_code_key ON transfer_attempt USING btree (transfer_code);

CREATE INDEX transfer_attempt_withdrawal_id_created_at_idx ON transfer_attempt USING btree (withdrawal_id, created_at);

CREATE UNIQUE INDEX transfer_attempt_withdrawal_id_key ON transfer_attempt USING btree (withdrawal_id);

CREATE INDEX transfer_recipient_agent_id_active_idx ON transfer_recipient USING btree (agent_id, active);

CREATE INDEX transfer_recipient_agent_id_network_active_idx ON transfer_recipient USING btree (agent_id, network, active);

CREATE UNIQUE INDEX transfer_recipient_recipient_code_key ON transfer_recipient USING btree (recipient_code);

CREATE UNIQUE INDEX voucher_allocation_order_item_id_key ON voucher_allocation USING btree (order_item_id);

CREATE UNIQUE INDEX voucher_allocation_voucher_id_key ON voucher_allocation USING btree (voucher_id);

CREATE INDEX voucher_batch_id_idx ON voucher USING btree (batch_id);

CREATE UNIQUE INDEX voucher_pin_fingerprint_key ON voucher USING btree (pin_fingerprint);

CREATE INDEX voucher_product_id_availability_batch_id_created_at_idx ON voucher USING btree (product_id, availability, batch_id, created_at);

CREATE UNIQUE INDEX voucher_serial_fingerprint_key ON voucher USING btree (serial_fingerprint);

CREATE UNIQUE INDEX wallet_account_agent_id_key ON wallet_account USING btree (agent_id);

CREATE INDEX wallet_hold_wallet_account_id_state_idx ON wallet_hold USING btree (wallet_account_id, state);

CREATE UNIQUE INDEX wallet_hold_withdrawal_id_key ON wallet_hold USING btree (withdrawal_id);

CREATE INDEX withdrawal_agent_id_requested_at_idx ON withdrawal USING btree (agent_id, requested_at);

CREATE UNIQUE INDEX withdrawal_manual_reference_key ON withdrawal USING btree (manual_reference);

CREATE INDEX withdrawal_state_requested_at_idx ON withdrawal USING btree (state, requested_at);

CREATE TRIGGER audit_event_append_only BEFORE DELETE OR UPDATE ON audit_event FOR EACH ROW EXECUTE FUNCTION reject_audit_event_mutation();

CREATE TRIGGER buyer_recovery_event_append_only BEFORE DELETE OR UPDATE ON buyer_recovery_event FOR EACH ROW EXECUTE FUNCTION reject_buyer_recovery_event_mutation();

CREATE TRIGGER inventory_event_append_only BEFORE DELETE OR UPDATE ON inventory_event FOR EACH ROW EXECUTE FUNCTION reject_inventory_event_mutation();

CREATE TRIGGER inventory_reservation_item_one_active BEFORE INSERT ON inventory_reservation_item FOR EACH ROW EXECUTE FUNCTION enforce_one_active_reservation_per_voucher();

CREATE TRIGGER prevent_ledger_entry_update_or_delete BEFORE DELETE OR UPDATE ON ledger_entry FOR EACH ROW EXECUTE FUNCTION protect_ledger_entry_immutability();

CREATE TRIGGER prevent_wallet_hold_snapshot_update BEFORE UPDATE ON wallet_hold FOR EACH ROW EXECUTE FUNCTION protect_wallet_hold_snapshot();

CREATE TRIGGER prevent_withdrawal_financial_snapshot_update BEFORE UPDATE ON withdrawal FOR EACH ROW EXECUTE FUNCTION protect_withdrawal_financial_snapshot();

CREATE TRIGGER validate_wallet_hold_withdrawal_snapshot_on_write BEFORE INSERT OR UPDATE ON wallet_hold FOR EACH ROW EXECUTE FUNCTION validate_wallet_hold_withdrawal_snapshot();

CREATE TRIGGER validate_withdrawal_wallet_owner_on_write BEFORE INSERT OR UPDATE ON withdrawal FOR EACH ROW EXECUTE FUNCTION validate_withdrawal_wallet_owner();

CREATE TRIGGER voucher_protect_immutable_fields BEFORE UPDATE ON voucher FOR EACH ROW EXECUTE FUNCTION protect_voucher_immutable_fields();

ALTER TABLE agent_onboarding
    ADD CONSTRAINT agent_onboarding_agent_id_fkey FOREIGN KEY (agent_id) REFERENCES agent(id) ON UPDATE CASCADE ON DELETE RESTRICT;

ALTER TABLE agent_pricing_override
    ADD CONSTRAINT agent_pricing_override_agent_id_fkey FOREIGN KEY (agent_id) REFERENCES agent(id) ON UPDATE CASCADE ON DELETE RESTRICT;

ALTER TABLE agent_pricing_override
    ADD CONSTRAINT agent_pricing_override_product_id_fkey FOREIGN KEY (product_id) REFERENCES product(id) ON UPDATE CASCADE ON DELETE RESTRICT;

ALTER TABLE agent_product_price
    ADD CONSTRAINT agent_product_price_agent_id_fkey FOREIGN KEY (agent_id) REFERENCES agent(id) ON UPDATE CASCADE ON DELETE RESTRICT;

ALTER TABLE agent_product_price
    ADD CONSTRAINT agent_product_price_product_id_fkey FOREIGN KEY (product_id) REFERENCES product(id) ON UPDATE CASCADE ON DELETE RESTRICT;

ALTER TABLE agent
    ADD CONSTRAINT agent_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES agent_tenant(id) ON UPDATE CASCADE ON DELETE RESTRICT;

ALTER TABLE audit_event
    ADD CONSTRAINT audit_event_actor_internal_user_id_fkey FOREIGN KEY (actor_internal_user_id) REFERENCES internal_user(id) ON UPDATE CASCADE ON DELETE RESTRICT;

ALTER TABLE buyer_recovery_challenge
    ADD CONSTRAINT buyer_recovery_challenge_order_id_fkey FOREIGN KEY (order_id) REFERENCES "order"(id) ON UPDATE CASCADE ON DELETE RESTRICT;

ALTER TABLE buyer_recovery_event
    ADD CONSTRAINT buyer_recovery_event_challenge_id_fkey FOREIGN KEY (challenge_id) REFERENCES buyer_recovery_challenge(id) ON UPDATE CASCADE ON DELETE RESTRICT;

ALTER TABLE delivery_attempt
    ADD CONSTRAINT delivery_attempt_delivery_message_id_fkey FOREIGN KEY (delivery_message_id) REFERENCES delivery_message(id) ON UPDATE CASCADE ON DELETE RESTRICT;

ALTER TABLE delivery_message
    ADD CONSTRAINT delivery_message_order_id_fkey FOREIGN KEY (order_id) REFERENCES "order"(id) ON UPDATE CASCADE ON DELETE RESTRICT;

ALTER TABLE delivery_message
    ADD CONSTRAINT delivery_message_order_item_id_fkey FOREIGN KEY (order_item_id) REFERENCES order_item(id) ON UPDATE CASCADE ON DELETE RESTRICT;

ALTER TABLE internal_auth_ceremony
    ADD CONSTRAINT internal_auth_ceremony_enrollment_token_id_fkey FOREIGN KEY (enrollment_token_id) REFERENCES internal_enrollment_token(id) ON UPDATE CASCADE ON DELETE RESTRICT;

ALTER TABLE internal_auth_ceremony
    ADD CONSTRAINT internal_auth_ceremony_internal_user_id_fkey FOREIGN KEY (internal_user_id) REFERENCES internal_user(id) ON UPDATE CASCADE ON DELETE RESTRICT;

ALTER TABLE internal_credential
    ADD CONSTRAINT internal_credential_internal_user_id_fkey FOREIGN KEY (internal_user_id) REFERENCES internal_user(id) ON UPDATE CASCADE ON DELETE RESTRICT;

ALTER TABLE internal_enrollment_token
    ADD CONSTRAINT internal_enrollment_token_created_by_internal_user_id_fkey FOREIGN KEY (created_by_internal_user_id) REFERENCES internal_user(id) ON UPDATE CASCADE ON DELETE RESTRICT;

ALTER TABLE internal_enrollment_token
    ADD CONSTRAINT internal_enrollment_token_internal_user_id_fkey FOREIGN KEY (internal_user_id) REFERENCES internal_user(id) ON UPDATE CASCADE ON DELETE RESTRICT;

ALTER TABLE inventory_batch
    ADD CONSTRAINT inventory_batch_product_id_fkey FOREIGN KEY (product_id) REFERENCES product(id) ON UPDATE CASCADE ON DELETE RESTRICT;

ALTER TABLE inventory_event
    ADD CONSTRAINT inventory_event_voucher_id_fkey FOREIGN KEY (voucher_id) REFERENCES voucher(id) ON UPDATE CASCADE ON DELETE RESTRICT;

ALTER TABLE inventory_reservation_item
    ADD CONSTRAINT inventory_reservation_item_reservation_id_fkey FOREIGN KEY (reservation_id) REFERENCES inventory_reservation(id) ON UPDATE CASCADE ON DELETE RESTRICT;

ALTER TABLE inventory_reservation_item
    ADD CONSTRAINT inventory_reservation_item_voucher_id_fkey FOREIGN KEY (voucher_id) REFERENCES voucher(id) ON UPDATE CASCADE ON DELETE RESTRICT;

ALTER TABLE inventory_reservation
    ADD CONSTRAINT inventory_reservation_order_id_fkey FOREIGN KEY (order_id) REFERENCES "order"(id) ON UPDATE CASCADE ON DELETE RESTRICT;

ALTER TABLE inventory_reservation
    ADD CONSTRAINT inventory_reservation_payment_attempt_id_fkey FOREIGN KEY (payment_attempt_id) REFERENCES payment_attempt(id) ON UPDATE CASCADE ON DELETE RESTRICT;

ALTER TABLE inventory_reservation
    ADD CONSTRAINT inventory_reservation_product_id_fkey FOREIGN KEY (product_id) REFERENCES product(id) ON UPDATE CASCADE ON DELETE RESTRICT;

ALTER TABLE ledger_entry
    ADD CONSTRAINT ledger_entry_order_id_fkey FOREIGN KEY (order_id) REFERENCES "order"(id) ON UPDATE CASCADE ON DELETE RESTRICT;

ALTER TABLE ledger_entry
    ADD CONSTRAINT ledger_entry_payment_attempt_id_fkey FOREIGN KEY (payment_attempt_id) REFERENCES payment_attempt(id) ON UPDATE CASCADE ON DELETE RESTRICT;

ALTER TABLE ledger_entry
    ADD CONSTRAINT ledger_entry_wallet_account_id_fkey FOREIGN KEY (wallet_account_id) REFERENCES wallet_account(id) ON UPDATE CASCADE ON DELETE RESTRICT;

ALTER TABLE "order"
    ADD CONSTRAINT order_accepted_payment_attempt_id_fkey FOREIGN KEY (accepted_payment_attempt_id) REFERENCES payment_attempt(id) ON UPDATE CASCADE ON DELETE RESTRICT;

ALTER TABLE "order"
    ADD CONSTRAINT order_agent_id_fkey FOREIGN KEY (agent_id) REFERENCES agent(id) ON UPDATE CASCADE ON DELETE RESTRICT;

ALTER TABLE order_item
    ADD CONSTRAINT order_item_order_id_fkey FOREIGN KEY (order_id) REFERENCES "order"(id) ON UPDATE CASCADE ON DELETE RESTRICT;

ALTER TABLE order_item
    ADD CONSTRAINT order_item_product_id_fkey FOREIGN KEY (product_id) REFERENCES product(id) ON UPDATE CASCADE ON DELETE RESTRICT;

ALTER TABLE "order"
    ADD CONSTRAINT order_product_id_fkey FOREIGN KEY (product_id) REFERENCES product(id) ON UPDATE CASCADE ON DELETE RESTRICT;

ALTER TABLE "order"
    ADD CONSTRAINT order_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES agent_tenant(id) ON UPDATE CASCADE ON DELETE RESTRICT;

ALTER TABLE otp_challenge
    ADD CONSTRAINT otp_challenge_agent_id_fkey FOREIGN KEY (agent_id) REFERENCES agent(id) ON UPDATE CASCADE ON DELETE RESTRICT;

ALTER TABLE payment_attempt
    ADD CONSTRAINT payment_attempt_order_id_fkey FOREIGN KEY (order_id) REFERENCES "order"(id) ON UPDATE CASCADE ON DELETE RESTRICT;

ALTER TABLE payment_event
    ADD CONSTRAINT payment_event_payment_attempt_id_fkey FOREIGN KEY (payment_attempt_id) REFERENCES payment_attempt(id) ON UPDATE CASCADE ON DELETE RESTRICT;

ALTER TABLE product_pricing_policy
    ADD CONSTRAINT product_pricing_policy_product_id_fkey FOREIGN KEY (product_id) REFERENCES product(id) ON UPDATE CASCADE ON DELETE RESTRICT;

ALTER TABLE refund
    ADD CONSTRAINT refund_approved_by_id_fkey FOREIGN KEY (approved_by_id) REFERENCES internal_user(id) ON UPDATE CASCADE ON DELETE RESTRICT;

ALTER TABLE refund
    ADD CONSTRAINT refund_order_id_fkey FOREIGN KEY (order_id) REFERENCES "order"(id) ON UPDATE CASCADE ON DELETE RESTRICT;

ALTER TABLE refund
    ADD CONSTRAINT refund_payment_attempt_id_fkey FOREIGN KEY (payment_attempt_id) REFERENCES payment_attempt(id) ON UPDATE CASCADE ON DELETE RESTRICT;

ALTER TABLE session
    ADD CONSTRAINT session_agent_id_fkey FOREIGN KEY (agent_id) REFERENCES agent(id) ON UPDATE CASCADE ON DELETE RESTRICT;

ALTER TABLE session
    ADD CONSTRAINT session_internal_user_id_fkey FOREIGN KEY (internal_user_id) REFERENCES internal_user(id) ON UPDATE CASCADE ON DELETE RESTRICT;

ALTER TABLE transfer_attempt
    ADD CONSTRAINT transfer_attempt_withdrawal_id_fkey FOREIGN KEY (withdrawal_id) REFERENCES withdrawal(id) ON UPDATE CASCADE ON DELETE RESTRICT;

ALTER TABLE transfer_recipient
    ADD CONSTRAINT transfer_recipient_agent_id_fkey FOREIGN KEY (agent_id) REFERENCES agent(id) ON UPDATE CASCADE ON DELETE RESTRICT;

ALTER TABLE voucher_allocation
    ADD CONSTRAINT voucher_allocation_order_item_id_fkey FOREIGN KEY (order_item_id) REFERENCES order_item(id) ON UPDATE CASCADE ON DELETE RESTRICT;

ALTER TABLE voucher_allocation
    ADD CONSTRAINT voucher_allocation_voucher_id_fkey FOREIGN KEY (voucher_id) REFERENCES voucher(id) ON UPDATE CASCADE ON DELETE RESTRICT;

ALTER TABLE voucher
    ADD CONSTRAINT voucher_batch_id_product_id_fkey FOREIGN KEY (batch_id, product_id) REFERENCES inventory_batch(id, product_id) ON UPDATE CASCADE ON DELETE RESTRICT;

ALTER TABLE voucher
    ADD CONSTRAINT voucher_product_id_fkey FOREIGN KEY (product_id) REFERENCES product(id) ON UPDATE CASCADE ON DELETE RESTRICT;

ALTER TABLE wallet_account
    ADD CONSTRAINT wallet_account_agent_id_fkey FOREIGN KEY (agent_id) REFERENCES agent(id) ON UPDATE CASCADE ON DELETE RESTRICT;

ALTER TABLE wallet_hold
    ADD CONSTRAINT wallet_hold_wallet_account_id_fkey FOREIGN KEY (wallet_account_id) REFERENCES wallet_account(id) ON UPDATE CASCADE ON DELETE RESTRICT;

ALTER TABLE wallet_hold
    ADD CONSTRAINT wallet_hold_withdrawal_id_fkey FOREIGN KEY (withdrawal_id) REFERENCES withdrawal(id) ON UPDATE CASCADE ON DELETE RESTRICT;

ALTER TABLE withdrawal
    ADD CONSTRAINT withdrawal_agent_id_fkey FOREIGN KEY (agent_id) REFERENCES agent(id) ON UPDATE CASCADE ON DELETE RESTRICT;

ALTER TABLE withdrawal
    ADD CONSTRAINT withdrawal_approved_by_id_fkey FOREIGN KEY (approved_by_id) REFERENCES internal_user(id) ON UPDATE CASCADE ON DELETE RESTRICT;

ALTER TABLE withdrawal
    ADD CONSTRAINT withdrawal_manual_paid_by_id_fkey FOREIGN KEY (manual_paid_by_id) REFERENCES internal_user(id) ON UPDATE CASCADE ON DELETE RESTRICT;

ALTER TABLE withdrawal
    ADD CONSTRAINT withdrawal_wallet_account_id_fkey FOREIGN KEY (wallet_account_id) REFERENCES wallet_account(id) ON UPDATE CASCADE ON DELETE RESTRICT;
