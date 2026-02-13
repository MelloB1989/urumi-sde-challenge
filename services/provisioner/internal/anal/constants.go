package anal

type Events string

const (
	USER_LOGIN           Events = "login"
	USER_SIGNUP          Events = "signup"
	USER_ONBOARDED       Events = "onboarded"
	USER_PROFILE_UPDATED Events = "profile_updated"

	SERVER_ERROR     Events = "$exception"
	BAD_REQUEST_400  Events = "bad_request_400"
	UNAUTHORIZED_401 Events = "unauthorized_401"
	SERVER_ERROR_500 Events = "server_error_500"

	DB_CONNECTION_ISSUE Events = "db_connection_issue"

	STORE_CREATED             Events = "store_created"
	STORE_CREATION_FAILED     Events = "store_creation_failed"
	STORE_UPGRADED            Events = "store_upgraded"
	STORE_UPGRADE_FAILED      Events = "store_upgrade_failed"
	STORE_ROLLED_BACK         Events = "store_rolled_back"
	STORE_ROLLBACK_FAILED     Events = "store_rollback_failed"
	STORE_DELETED             Events = "store_deleted"
	STORE_DELETE_FAILED       Events = "store_delete_failed"
	STORE_PROVISIONING_START  Events = "store_provisioning_start"
	STORE_PROVISIONING_FINISH Events = "store_provisioning_finish"
	STORE_QUOTA_EXCEEDED      Events = "store_quota_exceeded"
	STORE_RATE_LIMITED        Events = "store_rate_limited"
)

type Properties string

const (
	USER_ID      Properties = "uid"
	USER_EMAIL   Properties = "email"
	USER_NAME    Properties = "name"
	USER_ROLE    Properties = "role"
	USER_IP      Properties = "user_ip"
	USER_COUNTRY Properties = "user_country"

	AUTH_SOURCE Properties = "auth_source"

	ERROR_LIST        Properties = "$exception_list"
	ERROR_FINGERPRINT Properties = "$exception_fingerprint"
	ERROR_TYPE        Properties = "fail_type"
	ERROR_MESSAGE     Properties = "error_message"

	STORE_ID                 Properties = "store_id"
	STORE_NAME               Properties = "store_name"
	STORE_PLAN               Properties = "store_plan"
	STORE_VERSION            Properties = "store_version"
	STORE_NAMESPACE          Properties = "store_namespace"
	STORE_ACTION             Properties = "store_action"
	STORE_STATUS             Properties = "store_status"
	STORE_PROVISION_DURATION Properties = "provision_duration_ms"
	STORE_ERROR_REASON       Properties = "store_error_reason"
)
