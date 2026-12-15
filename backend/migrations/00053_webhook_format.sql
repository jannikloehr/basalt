-- +goose Up
-- Format of a webhook: Basalt's signed JSON, or a chat message (Slack and
-- compatible such as Mattermost, Rocket.Chat; Microsoft Teams via a
-- Workflows webhook with an Adaptive Card). Chat messages stay thin: kinds
-- and counts of changes and a link, no contents and no names.
ALTER TABLE webhook ADD COLUMN format text NOT NULL DEFAULT 'basalt' CHECK (format IN ('basalt', 'slack', 'teams'));

-- +goose Down
ALTER TABLE webhook DROP COLUMN format;
