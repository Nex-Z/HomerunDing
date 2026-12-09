GRANT CONNECT ON DATABASE homerunding TO homerunding_app;
GRANT USAGE ON SCHEMA ding TO homerunding_app;
GRANT SELECT, UPDATE ON ding.state, ding.notifications TO homerunding_app;
GRANT SELECT, INSERT ON ding.history TO homerunding_app;
GRANT SELECT, INSERT, UPDATE ON ding.reports, ding.commands TO homerunding_app;
GRANT USAGE ON ALL SEQUENCES IN SCHEMA ding TO homerunding_app;
