ALTER TABLE eais_room_contexts
    ADD COLUMN IF NOT EXISTS summary text DEFAULT ''::text NOT NULL,
    ADD COLUMN IF NOT EXISTS summarized_messages integer DEFAULT 0 NOT NULL,
    ADD COLUMN IF NOT EXISTS summary_updated_at timestamp with time zone;

ALTER TABLE eais_room_contexts
    DROP CONSTRAINT IF EXISTS eais_room_contexts_summarized_messages_check;
ALTER TABLE eais_room_contexts
    ADD CONSTRAINT eais_room_contexts_summarized_messages_check CHECK (summarized_messages >= 0);
