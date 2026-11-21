# Oracle server for JSDuck (formal-plan.md 1.3). Protocol: see ../PROTOCOL.md.
# Usage: ruby -E UTF-8:UTF-8 --disable-gems jsduck.rb <type_parser.rb>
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
    puts JSON.generate({ input: input, accepted: accepted })
  rescue StandardError, SystemStackError => e
    puts JSON.generate({ input: input, error: "#{e.class}: #{e.message}" })
  end
end
