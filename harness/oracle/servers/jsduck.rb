# Oracle server for JSDuck (formal-plan.md 1.3): reads one JSON string per
# line and answers {"accepted": bool}. Usage: ruby jsduck.rb <type_parser.rb>
require 'json'
load ARGV[0]

# Treats every name as known so that only syntax is checked.
class KnownRelations
  def [](_name) nil end
  def ignore?(_name) true end
end

class StubFormatter
  def relations; KnownRelations.new; end
  def link(*args) args[0] end
end

$stdout.sync = true
$stdin.each_line do |line|
  input = JSON.parse(line, quirks_mode: true)
  begin
    accepted = JsDuck::TypeParser.new(StubFormatter.new).parse(input) ? true : false
    puts JSON.generate({ accepted: accepted })
  rescue StandardError => e
    puts JSON.generate({ error: "#{e.class}: #{e.message}" })
  end
end
