import { createClient } from "@connectrpc/connect";
import { createConnectTransport } from "@connectrpc/connect-web";

import { BottleService } from "@gen/floc/bottle/v1/bottle_pb";
import { CaveService } from "@gen/floc/cave/v1/cave_pb";
import { IamService } from "@gen/floc/iam/v1/iam_pb";
import { NotificationService } from "@gen/floc/notification/v1/notification_pb";
import { SettingsService } from "@gen/floc/settings/v1/settings_pb";
import { SyncService } from "@gen/floc/sync/v1/sync_pb";

// Même origine que la SPA : en prod le binaire Go sert front + RPC ; en dev,
// Vite relaie /floc.*.v1 vers le backend (:8080).
// credentials:"include" : indispensable pour que le cookie de session (IAM) soit
// émis et renvoyé, y compris derrière le proxy Vite en dev.
const transport = createConnectTransport({
  baseUrl: window.location.origin,
  fetch: (input, init) => fetch(input, { ...init, credentials: "include" }),
});

export const caveClient = createClient(CaveService, transport);
export const bottleClient = createClient(BottleService, transport);
export const syncClient = createClient(SyncService, transport);
export const settingsClient = createClient(SettingsService, transport);
export const iamClient = createClient(IamService, transport);
export const notificationClient = createClient(NotificationService, transport);
