-- The inbox moved to the notify engine, which owns the message, its read flag
-- and its count. This table was the app's copy of that truth: after the read
-- path and the worker both stopped naming it, nothing writes and nothing reads
-- it. Dropping it here keeps the ownership boundary honest — a table no unit
-- owns is a table a recipe could claim by accident.
DROP TABLE IF EXISTS notifications;
